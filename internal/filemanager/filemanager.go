package filemanager

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
)

type FileItem struct {
	Name          string `json:"name"`
	Path          string `json:"path"`
	IsDir         bool   `json:"isDir"`
	Size          int64  `json:"size"`
	ModTime       int64  `json:"modTime"`
	Mode          string `json:"mode"`
	OctalMode     string `json:"octalMode"`
	UID           int    `json:"uid"`
	GID           int    `json:"gid"`
	Owner         string `json:"owner"`
	IsSymlink     bool   `json:"isSymlink"`
	SymlinkTarget string `json:"symlinkTarget"`
	IsText        bool   `json:"isText"`
	Extension     string `json:"extension"`
}

const MaxEditableBytes = 2 * 1024 * 1024 // 2 MB limit

var textExtensions = map[string]bool{
	".txt": true, ".log": true, ".json": true, ".yaml": true, ".yml": true,
	".toml": true, ".ini": true, ".conf": true, ".cfg": true, ".env": true,
	".sh": true, ".bash": true, ".zsh": true, ".py": true, ".go": true,
	".js": true, ".ts": true, ".vue": true, ".jsx": true, ".tsx": true,
	".html": true, ".css": true, ".scss": true, ".less": true, ".md": true,
	".xml": true, ".sql": true, ".service": true, ".dockerfile": true,
	".gitignore": true, ".gitattributes": true, ".editorconfig": true,
}

func CleanPath(targetPath string) string {
	if targetPath == "" {
		return "/"
	}
	clean := filepath.Clean(targetPath)
	if !filepath.IsAbs(clean) {
		clean = "/" + clean
	}
	return filepath.Clean(clean)
}

func ListDirectory(dirPath string) ([]FileItem, error) {
	cleanDir := CleanPath(dirPath)

	entries, err := os.ReadDir(cleanDir)
	if err != nil {
		return nil, err
	}

	var items []FileItem
	for _, entry := range entries {
		fullPath := filepath.Join(cleanDir, entry.Name())
		info, err := entry.Info()
		if err != nil {
			continue
		}

		item := buildFileItem(entry.Name(), fullPath, info)
		items = append(items, item)
	}

	// Sort directories first, then alphabetically
	sort.Slice(items, func(i, j int) bool {
		if items[i].IsDir != items[j].IsDir {
			return items[i].IsDir
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})

	return items, nil
}

func buildFileItem(name, fullPath string, info os.FileInfo) FileItem {
	mode := info.Mode()
	isDir := info.IsDir()
	isSymlink := mode&os.ModeSymlink != 0
	symlinkTarget := ""

	if isSymlink {
		if target, err := os.Readlink(fullPath); err == nil {
			symlinkTarget = target
		}
	}

	octalMode := fmt.Sprintf("%04o", mode.Perm())
	uid := 0
	gid := 0
	ownerStr := "root"

	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		uid = int(stat.Uid)
		gid = int(stat.Gid)
		if u, err := user.LookupId(strconv.Itoa(uid)); err == nil {
			ownerStr = u.Username
		} else {
			ownerStr = strconv.Itoa(uid)
		}
	}

	ext := strings.ToLower(filepath.Ext(name))
	isText := isDir == false && (textExtensions[ext] || info.Size() <= 512*1024)

	return FileItem{
		Name:          name,
		Path:          fullPath,
		IsDir:         isDir,
		Size:          info.Size(),
		ModTime:       info.ModTime().Unix(),
		Mode:          mode.String(),
		OctalMode:     octalMode,
		UID:           uid,
		GID:           gid,
		Owner:         ownerStr,
		IsSymlink:     isSymlink,
		SymlinkTarget: symlinkTarget,
		IsText:        isText,
		Extension:     ext,
	}
}

func ReadFile(filePath string) (string, int64, error) {
	cleanPath := CleanPath(filePath)

	info, err := os.Stat(cleanPath)
	if err != nil {
		return "", 0, err
	}

	if info.IsDir() {
		return "", 0, errors.New("目标路径是一个目录，无法作为文本读取")
	}

	if info.Size() > MaxEditableBytes {
		return "", info.Size(), fmt.Errorf("FILE_TOO_LARGE:%d", info.Size())
	}

	content, err := os.ReadFile(cleanPath)
	if err != nil {
		return "", info.Size(), err
	}

	return string(content), info.Size(), nil
}

func WriteFile(filePath string, content string) error {
	cleanPath := CleanPath(filePath)

	// Check if file exists to preserve permissions
	mode := os.FileMode(0644)
	if info, err := os.Stat(cleanPath); err == nil {
		mode = info.Mode().Perm()
	}

	// Ensure parent directory exists
	_ = os.MkdirAll(filepath.Dir(cleanPath), 0755)

	return os.WriteFile(cleanPath, []byte(content), mode)
}

func CreateItem(targetPath string, isDir bool) error {
	cleanPath := CleanPath(targetPath)

	if _, err := os.Stat(cleanPath); err == nil {
		return errors.New("目标文件或目录已存在")
	}

	if isDir {
		return os.MkdirAll(cleanPath, 0755)
	}

	_ = os.MkdirAll(filepath.Dir(cleanPath), 0755)
	f, err := os.OpenFile(cleanPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	return f.Close()
}

func RenameOrMove(oldPath, newPath string) error {
	cleanOld := CleanPath(oldPath)
	cleanNew := CleanPath(newPath)

	if cleanOld == cleanNew {
		return nil
	}

	_ = os.MkdirAll(filepath.Dir(cleanNew), 0755)
	return os.Rename(cleanOld, cleanNew)
}

func DeleteItem(targetPath string) error {
	cleanPath := CleanPath(targetPath)

	// Protection against deleting system root
	protected := map[string]bool{
		"/": true, "/bin": true, "/boot": true, "/dev": true,
		"/etc": true, "/lib": true, "/lib64": true, "/proc": true,
		"/sys": true, "/usr": true, "/sbin": true,
	}
	if protected[cleanPath] {
		return fmt.Errorf("系统关键根目录不允许直接删除: %s", cleanPath)
	}

	return os.RemoveAll(cleanPath)
}

func ChangePermissions(targetPath string, octalMode string) error {
	cleanPath := CleanPath(targetPath)

	cleanOctal := strings.TrimPrefix(octalMode, "0")
	parsed, err := strconv.ParseUint(cleanOctal, 8, 32)
	if err != nil {
		return fmt.Errorf("无效的八进制权限格式: %s", octalMode)
	}

	return os.Chmod(cleanPath, os.FileMode(parsed))
}

func ChangeOwner(targetPath string, uid, gid int) error {
	cleanPath := CleanPath(targetPath)
	return os.Chown(cleanPath, uid, gid)
}

func SaveUploadedFile(fileHeader *multipart.FileHeader, destDir string) (string, error) {
	cleanDir := CleanPath(destDir)
	_ = os.MkdirAll(cleanDir, 0755)

	destPath := filepath.Join(cleanDir, fileHeader.Filename)

	src, err := fileHeader.Open()
	if err != nil {
		return "", err
	}
	defer src.Close()

	dst, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return "", err
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		return "", err
	}

	return destPath, nil
}

type ArchiveEntry struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"`
	IsDir   bool   `json:"isDir"`
	Mode    string `json:"mode"`
}

type ArchiveInspectionResult struct {
	Path       string         `json:"path"`
	Filename   string         `json:"filename"`
	Format     string         `json:"format"`
	TotalFiles int            `json:"totalFiles"`
	TotalDirs  int            `json:"totalDirs"`
	TotalSize  int64          `json:"totalSize"`
	Truncated  bool           `json:"truncated"`
	Entries    []ArchiveEntry `json:"entries"`
}

const MaxArchiveEntries = 5000

func InspectArchive(filePath string) (*ArchiveInspectionResult, error) {
	cleanPath := CleanPath(filePath)

	info, err := os.Stat(cleanPath)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, errors.New("目标路径是一个目录，不是压缩包")
	}

	lower := strings.ToLower(filepath.Base(cleanPath))

	if strings.HasSuffix(lower, ".zip") {
		return inspectZip(cleanPath)
	} else if strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz") {
		return inspectTarGz(cleanPath)
	} else if strings.HasSuffix(lower, ".tar") {
		return inspectTar(cleanPath)
	}

	return nil, fmt.Errorf("暂不支持该压缩包格式预览: %s", filepath.Base(cleanPath))
}

func inspectZip(cleanPath string) (*ArchiveInspectionResult, error) {
	r, err := zip.OpenReader(cleanPath)
	if err != nil {
		return nil, fmt.Errorf("打开 ZIP 归档失败: %v", err)
	}
	defer r.Close()

	capacity := len(r.File)
	if capacity > MaxArchiveEntries {
		capacity = MaxArchiveEntries
	}

	res := &ArchiveInspectionResult{
		Path:     cleanPath,
		Filename: filepath.Base(cleanPath),
		Format:   "ZIP",
		Entries:  make([]ArchiveEntry, 0, capacity),
	}

	for i, f := range r.File {
		isDir := f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/")
		if isDir {
			res.TotalDirs++
		} else {
			res.TotalFiles++
			res.TotalSize += int64(f.UncompressedSize64)
		}

		if len(res.Entries) < MaxArchiveEntries {
			res.Entries = append(res.Entries, ArchiveEntry{
				Name:    f.Name,
				Size:    int64(f.UncompressedSize64),
				ModTime: f.Modified.Unix(),
				IsDir:   isDir,
				Mode:    f.Mode().String(),
			})
		} else if i >= MaxArchiveEntries {
			res.Truncated = true
		}
	}

	return res, nil
}

func inspectTarGz(cleanPath string) (*ArchiveInspectionResult, error) {
	f, err := os.Open(cleanPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	gr, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("解压 gzip 流失败: %v", err)
	}
	defer gr.Close()

	return inspectTarReader(gr, cleanPath, "TAR.GZ")
}

func inspectTar(cleanPath string) (*ArchiveInspectionResult, error) {
	f, err := os.Open(cleanPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	return inspectTarReader(f, cleanPath, "TAR")
}

func inspectTarReader(r io.Reader, cleanPath, format string) (*ArchiveInspectionResult, error) {
	tr := tar.NewReader(r)

	res := &ArchiveInspectionResult{
		Path:     cleanPath,
		Filename: filepath.Base(cleanPath),
		Format:   format,
		Entries:  make([]ArchiveEntry, 0, 128),
	}

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("读取 TAR 格式失败: %v", err)
		}

		isDir := hdr.Typeflag == tar.TypeDir || strings.HasSuffix(hdr.Name, "/")
		if isDir {
			res.TotalDirs++
		} else {
			res.TotalFiles++
			res.TotalSize += hdr.Size
		}

		if len(res.Entries) < MaxArchiveEntries {
			res.Entries = append(res.Entries, ArchiveEntry{
				Name:    hdr.Name,
				Size:    hdr.Size,
				ModTime: hdr.ModTime.Unix(),
				IsDir:   isDir,
				Mode:    hdr.FileInfo().Mode().String(),
			})
		} else {
			res.Truncated = true
		}
	}

	return res, nil
}

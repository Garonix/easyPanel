//go:build windows

package filemanager

import (
	"os"
	"os/user"
)

func getFileOwnerInfo(info os.FileInfo) (int, int, string) {
	ownerStr := "Administrator"
	if u, err := user.Current(); err == nil {
		ownerStr = u.Username
	}
	return 0, 0, ownerStr
}

func changeOwnerPlatform(cleanPath string, uid, gid int) error {
	return nil
}

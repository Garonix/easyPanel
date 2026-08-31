//go:build !windows

package filemanager

import (
	"os"
	"os/user"
	"strconv"
	"syscall"
)

func getFileOwnerInfo(info os.FileInfo) (int, int, string) {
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
	return uid, gid, ownerStr
}

func changeOwnerPlatform(cleanPath string, uid, gid int) error {
	return os.Chown(cleanPath, uid, gid)
}

//go:build linux

package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go-file/internal/backupartifact"
	"golang.org/x/sys/unix"
)

func platformSupported() bool {
	return true
}

func readLimitedRegularWithPolicy(path string, limit int64, secret bool) ([]byte, error) {
	parentFD, name, err := openSafeParent(path)
	if err != nil || limit < 1 {
		return nil, backupartifact.ErrUnsafePath
	}
	defer unix.Close(parentFD)
	how := &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NOFOLLOW | unix.O_NONBLOCK),
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_SYMLINKS,
	}
	fd, err := unix.Openat2(parentFD, name, how)
	if err != nil {
		return nil, backupartifact.ErrUnsafePath
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	var before unix.Stat_t
	if err := unix.Fstat(fd, &before); err != nil || !safeOpenedFile(before, limit, secret) || hasPOSIXACL(fd) {
		return nil, backupartifact.ErrUnsafePath
	}
	contents, err := io.ReadAll(io.LimitReader(file, limit+1))
	var after unix.Stat_t
	if err != nil || len(contents) == 0 || int64(len(contents)) > limit || unix.Fstat(fd, &after) != nil || !sameFile(before, after) || hasPOSIXACL(fd) {
		return nil, backupartifact.ErrUnsafePath
	}
	return contents, nil
}

func writeCreateOnly(path string, data []byte) error {
	parentFD, name, err := openSafeParent(path)
	if err != nil || len(data) == 0 {
		return backupartifact.ErrUnsafePath
	}
	defer unix.Close(parentFD)
	fd, err := unix.Openat(parentFD, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0o600)
	if errors.Is(err, unix.EEXIST) {
		return backupartifact.ErrArtifactExists
	}
	if err != nil {
		return backupartifact.ErrUnsafePath
	}
	file := os.NewFile(uintptr(fd), path)
	ok := false
	defer func() {
		_ = file.Close()
		if !ok {
			_ = unix.Unlinkat(parentFD, name, 0)
		}
	}()
	if err := unix.Fchmod(fd, 0o600); err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := unix.Fsync(parentFD); err != nil {
		return err
	}
	ok = true
	return nil
}

func openApplicationPayloadFIFOs(ctx context.Context, path string) (backupartifact.ApplicationPayloadSources, func(), error) {
	if ctx == nil {
		return backupartifact.ApplicationPayloadSources{}, func() {}, backupartifact.ErrInvalidRecord
	}
	if !canonicalAbsolutePath(path) || !safeFileAncestors(filepath.Join(path, "member")) {
		return backupartifact.ApplicationPayloadSources{}, func() {}, backupartifact.ErrUnsafePath
	}
	how := &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC | unix.O_NOFOLLOW),
		Resolve: unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_SYMLINKS,
	}
	directoryFD, err := unix.Openat2(unix.AT_FDCWD, path, how)
	if err != nil {
		return backupartifact.ApplicationPayloadSources{}, func() {}, backupartifact.ErrUnsafePath
	}
	directory := os.NewFile(uintptr(directoryFD), path)
	files := make([]*os.File, 0, 8)
	closeFiles := func() {
		for _, file := range files {
			_ = file.Close()
		}
		_ = directory.Close()
	}
	var directoryStat unix.Stat_t
	if err := unix.Fstat(directoryFD, &directoryStat); err != nil || !safePayloadFIFODirectory(directoryStat) || hasPOSIXACL(directoryFD) {
		closeFiles()
		return backupartifact.ApplicationPayloadSources{}, func() {}, backupartifact.ErrUnsafePath
	}
	names, err := directory.Readdirnames(-1)
	expected := []string{".ready", ".start", "app-data.tar", "bind-files.txt", "deploy-config.tar", "environment.env", "images.txt", "mysql-tls.tar", "mysql.sql", "secrets.tar"}
	sort.Strings(names)
	if err != nil || strings.Join(names, "\n") != strings.Join(expected, "\n") {
		closeFiles()
		return backupartifact.ApplicationPayloadSources{}, func() {}, backupartifact.ErrUnsafePath
	}
	dataNames := expected[2:]
	opened := make(map[string]io.Reader, len(dataNames))
	for _, name := range dataNames {
		fifoHow := &unix.OpenHow{
			Flags:   uint64(unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NOFOLLOW | unix.O_NONBLOCK),
			Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_SYMLINKS,
		}
		fd, openErr := unix.Openat2(directoryFD, name, fifoHow)
		if openErr != nil {
			closeFiles()
			return backupartifact.ApplicationPayloadSources{}, func() {}, backupartifact.ErrUnsafePath
		}
		file := os.NewFile(uintptr(fd), filepath.Join(path, name))
		files = append(files, file)
		var stat unix.Stat_t
		if statErr := unix.Fstat(fd, &stat); statErr != nil || !safePayloadFIFO(stat) || hasPOSIXACL(fd) {
			closeFiles()
			return backupartifact.ApplicationPayloadSources{}, func() {}, backupartifact.ErrUnsafePath
		}
		opened[name] = &stableFIFOReader{ctx: ctx, file: file, before: stat}
	}
	// READY must not be sent until .start has a reader: the producer closes its writer immediately after START.
	startHow := &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NOFOLLOW | unix.O_NONBLOCK),
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_SYMLINKS,
	}
	startFD, startErr := unix.Openat2(directoryFD, ".start", startHow)
	if startErr != nil {
		closeFiles()
		return backupartifact.ApplicationPayloadSources{}, func() {}, backupartifact.ErrUnsafePath
	}
	start := os.NewFile(uintptr(startFD), filepath.Join(path, ".start"))
	files = append(files, start)
	var startStat unix.Stat_t
	if err := unix.Fstat(startFD, &startStat); err != nil || !safePayloadFIFO(startStat) || hasPOSIXACL(startFD) {
		closeFiles()
		return backupartifact.ApplicationPayloadSources{}, func() {}, backupartifact.ErrUnsafePath
	}
	readyHow := &unix.OpenHow{
		Flags:   uint64(unix.O_WRONLY | unix.O_CLOEXEC | unix.O_NOFOLLOW | unix.O_NONBLOCK),
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_SYMLINKS,
	}
	readyFD, readyErr := unix.Openat2(directoryFD, ".ready", readyHow)
	if readyErr != nil {
		closeFiles()
		return backupartifact.ApplicationPayloadSources{}, func() {}, backupartifact.ErrUnsafePath
	}
	var readyStat unix.Stat_t
	if err := unix.Fstat(readyFD, &readyStat); err != nil || !safePayloadFIFO(readyStat) || hasPOSIXACL(readyFD) {
		_ = unix.Close(readyFD)
		closeFiles()
		return backupartifact.ApplicationPayloadSources{}, func() {}, backupartifact.ErrUnsafePath
	}
	ready := os.NewFile(uintptr(readyFD), filepath.Join(path, ".ready"))
	written, writeErr := ready.Write([]byte("READY\n"))
	var readyAfter unix.Stat_t
	readyStable := unix.Fstat(readyFD, &readyAfter) == nil && samePayloadFIFO(readyStat, readyAfter) && !hasPOSIXACL(readyFD)
	if closeErr := ready.Close(); writeErr != nil || written != len("READY\n") || !readyStable || closeErr != nil {
		closeFiles()
		return backupartifact.ApplicationPayloadSources{}, func() {}, backupartifact.ErrUnsafePath
	}
	startReader := &stableFIFOReader{ctx: ctx, file: start, before: startStat}
	startSignal := make([]byte, len("START\n"))
	if _, err := io.ReadFull(startReader, startSignal); err != nil || string(startSignal) != "START\n" {
		closeFiles()
		return backupartifact.ApplicationPayloadSources{}, func() {}, backupartifact.ErrUnsafePath
	}
	var trailing [1]byte
	if read, err := startReader.Read(trailing[:]); read != 0 || !errors.Is(err, io.EOF) {
		closeFiles()
		return backupartifact.ApplicationPayloadSources{}, func() {}, backupartifact.ErrUnsafePath
	}
	if err := start.Close(); err != nil {
		closeFiles()
		return backupartifact.ApplicationPayloadSources{}, func() {}, backupartifact.ErrUnsafePath
	}
	var after unix.Stat_t
	if err := unix.Fstat(directoryFD, &after); err != nil || !sameFile(directoryStat, after) || hasPOSIXACL(directoryFD) {
		closeFiles()
		return backupartifact.ApplicationPayloadSources{}, func() {}, backupartifact.ErrUnsafePath
	}
	opened["bind-files.txt"].(*stableFIFOReader).final = func() error {
		var final unix.Stat_t
		if err := unix.Fstat(directoryFD, &final); err != nil || !sameFile(directoryStat, final) || hasPOSIXACL(directoryFD) {
			return backupartifact.ErrUnsafePath
		}
		return nil
	}
	return backupartifact.ApplicationPayloadSources{
		MySQLSQL: opened["mysql.sql"], AppDataTar: opened["app-data.tar"], SecretsTar: opened["secrets.tar"],
		MySQLTLSTar: opened["mysql-tls.tar"], DeployConfigTar: opened["deploy-config.tar"], EnvironmentEnv: opened["environment.env"],
		ImagesTXT: opened["images.txt"], BindFilesTXT: opened["bind-files.txt"],
	}, closeFiles, nil
}

type stableFIFOReader struct {
	ctx      context.Context
	file     *os.File
	before   unix.Stat_t
	final    func() error
	verified bool
}

func (reader *stableFIFOReader) Read(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	var read int
	var err error
	for {
		if contextErr := reader.ctx.Err(); contextErr != nil {
			return 0, contextErr
		}
		read, err = unix.Read(int(reader.file.Fd()), data)
		if !errors.Is(err, unix.EAGAIN) && !errors.Is(err, unix.EWOULDBLOCK) {
			break
		}
		poll := []unix.PollFd{{Fd: int32(reader.file.Fd()), Events: unix.POLLIN | unix.POLLHUP | unix.POLLERR}}
		if _, pollErr := unix.Poll(poll, 100); pollErr != nil && !errors.Is(pollErr, unix.EINTR) {
			return 0, backupartifact.ErrUnsafePath
		}
	}
	if err == nil && read == 0 {
		err = io.EOF
	}
	if !errors.Is(err, io.EOF) || reader.verified {
		return read, err
	}
	if err := reader.verify(); err != nil {
		return read, err
	}
	return read, err
}

func (reader *stableFIFOReader) verify() error {
	if reader.verified {
		return nil
	}
	reader.verified = true
	var after unix.Stat_t
	if statErr := unix.Fstat(int(reader.file.Fd()), &after); statErr != nil || !samePayloadFIFO(reader.before, after) || hasPOSIXACL(int(reader.file.Fd())) {
		return backupartifact.ErrUnsafePath
	}
	if reader.final != nil {
		if finalErr := reader.final(); finalErr != nil {
			return finalErr
		}
	}
	return nil
}

func safePayloadFIFODirectory(stat unix.Stat_t) bool {
	ownerOK := stat.Uid == 0 && stat.Gid == 0 || stat.Uid == uint32(os.Geteuid()) && stat.Gid == uint32(os.Getegid())
	return stat.Mode&unix.S_IFMT == unix.S_IFDIR && stat.Mode&0o7777 == 0o700 && stat.Nlink == 2 && ownerOK
}

func safePayloadFIFO(stat unix.Stat_t) bool {
	ownerOK := stat.Uid == 0 && stat.Gid == 0 || stat.Uid == uint32(os.Geteuid()) && stat.Gid == uint32(os.Getegid())
	return stat.Mode&unix.S_IFMT == unix.S_IFIFO && stat.Mode&0o7777 == 0o600 && stat.Nlink == 1 && ownerOK
}

func samePayloadFIFO(left, right unix.Stat_t) bool {
	return left.Dev == right.Dev && left.Ino == right.Ino && left.Mode == right.Mode && left.Uid == right.Uid &&
		left.Gid == right.Gid && left.Nlink == right.Nlink && left.Rdev == right.Rdev
}

func openSafeParent(path string) (int, string, error) {
	if !canonicalAbsolutePath(path) || !safeFileAncestors(path) {
		return -1, "", backupartifact.ErrUnsafePath
	}
	name := filepath.Base(path)
	if name == "." || name == ".." || strings.ContainsAny(name, `/\\\x00`) {
		return -1, "", backupartifact.ErrUnsafePath
	}
	how := &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC | unix.O_NOFOLLOW),
		Resolve: unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_SYMLINKS,
	}
	parentFD, err := unix.Openat2(unix.AT_FDCWD, filepath.Dir(path), how)
	if err != nil {
		return -1, "", backupartifact.ErrUnsafePath
	}
	var stat unix.Stat_t
	if err := unix.Fstat(parentFD, &stat); err != nil || !safeOpenedDirectory(stat) || hasPOSIXACL(parentFD) {
		unix.Close(parentFD)
		return -1, "", backupartifact.ErrUnsafePath
	}
	return parentFD, name, nil
}

func safeOpenedDirectory(stat unix.Stat_t) bool {
	ownerOK := stat.Uid == 0 && stat.Gid == 0 || stat.Uid == uint32(os.Geteuid()) && stat.Gid == uint32(os.Getegid())
	stickyRoot := stat.Uid == 0 && stat.Gid == 0 && stat.Mode&unix.S_ISVTX != 0
	return stat.Mode&unix.S_IFMT == unix.S_IFDIR && ownerOK && (stat.Mode&0o022 == 0 || stickyRoot)
}

func safeOpenedFile(stat unix.Stat_t, maximum int64, secret bool) bool {
	ownerOK := stat.Uid == 0 && stat.Gid == 0 || stat.Uid == uint32(os.Geteuid()) && stat.Gid == uint32(os.Getegid())
	mode := stat.Mode & 0o7777
	modeOK := mode&0o022 == 0
	if secret {
		modeOK = mode == 0o400 || mode == 0o600
	}
	return stat.Mode&unix.S_IFMT == unix.S_IFREG && ownerOK && modeOK && stat.Nlink == 1 && stat.Size > 0 && stat.Size <= maximum
}

func safeFileAncestors(path string) bool {
	for current := filepath.Dir(path); ; current = filepath.Dir(current) {
		fd, err := unix.Open(current, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return false
		}
		var stat unix.Stat_t
		statErr := unix.Fstat(fd, &stat)
		acl := hasPOSIXACL(fd)
		_ = unix.Close(fd)
		ownerOK := stat.Uid == 0 && stat.Gid == 0 || stat.Uid == uint32(os.Geteuid()) && stat.Gid == uint32(os.Getegid())
		stickyRoot := stat.Uid == 0 && stat.Gid == 0 && stat.Mode&unix.S_ISVTX != 0
		if statErr != nil || acl || stat.Mode&unix.S_IFMT != unix.S_IFDIR || !ownerOK || stat.Mode&0o022 != 0 && !stickyRoot {
			return false
		}
		next := filepath.Dir(current)
		if next == current {
			return true
		}
	}
}

func hasPOSIXACL(fd int) bool {
	for _, name := range []string{"system.posix_acl_access", "system.posix_acl_default"} {
		_, err := unix.Fgetxattr(fd, name, nil)
		if err == nil || !errors.Is(err, unix.ENODATA) && !errors.Is(err, unix.ENOTSUP) && !errors.Is(err, unix.EOPNOTSUPP) {
			return true
		}
	}
	return false
}

func sameFile(left, right unix.Stat_t) bool {
	return left.Dev == right.Dev && left.Ino == right.Ino && left.Mode == right.Mode && left.Uid == right.Uid && left.Gid == right.Gid &&
		left.Nlink == right.Nlink && left.Size == right.Size && left.Mtim == right.Mtim && left.Ctim == right.Ctim
}

package main

import (
	"archive/zip"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

func openCodeReleaseRedirect(r *http.Request, via []*http.Request) error {
	if len(via) > 4 || r.URL.Scheme != "https" || r.URL.Host != "release-assets.githubusercontent.com" || r.URL.User != nil {
		return http.ErrUseLastResponse
	}
	return nil
}

// GitHub v2.7.0 contains exactly one regular file at the archive root.
// Never use archive-supplied names as filesystem paths.
func unpackOpenCodeZIP(root string, data io.ReaderAt, n int64) error {
	const maxExe = 512 << 20
	z, err := zip.NewReader(data, n)
	if err != nil || len(z.File) != 1 {
		return errors.New("OpenCode 安装包结构不正确")
	}
	entry := z.File[0]
	if entry.Name != "opencode.exe" || !entry.Mode().IsRegular() || entry.UncompressedSize64 == 0 || entry.UncompressedSize64 > maxExe {
		return errors.New("OpenCode 安装包中的文件或大小不正确")
	}
	in, err := entry.Open()
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	if err = os.Mkdir(root, 0700); err != nil {
		return err
	}
	out, err := os.OpenFile(filepath.Join(root, "opencode.exe"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0700)
	if err != nil {
		return err
	}
	copied, copyErr := io.Copy(out, io.LimitReader(in, maxExe+1))
	closeErr := out.Close()
	if copyErr != nil || copied != int64(entry.UncompressedSize64) {
		return errors.New("解压 OpenCode 失败，请检查磁盘空间和文件完整性")
	}
	return closeErr
}

package deploy

import (
	"archive/zip"
	"context"
	"os"
	"testing"
)

func TestWriteSiteZipNameEncoding(t *testing.T) {
	site := writeSite(t, map[string]string{"中文/index.html": "cn", "a.css": "css"})
	files, err := collectSiteFiles(site)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		names    zipNameEncoding
		wantFlag bool
	}{
		{zipNamesUTF8Flagged, true},
		{zipNamesRawUTF8, false},
	} {
		path, _, err := writeSiteZip(context.Background(), files, "", tc.names)
		if err != nil {
			t.Fatal(err)
		}
		zr, err := zip.OpenReader(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, zf := range zr.File {
			if zf.Name == "中文/index.html" {
				if got := zf.Flags&0x800 != 0; got != tc.wantFlag {
					t.Errorf("编码方式 %d：UTF-8 标记 = %v，期望 %v", tc.names, got, tc.wantFlag)
				}
			}
		}
		_ = zr.Close()
		_ = os.Remove(path)
	}
}

func TestCollectSiteFilesSkipsRootCNAMEOnly(t *testing.T) {
	site := writeSite(t, map[string]string{
		"index.html":      "home",
		"CNAME":           "example.com",
		"docs/CNAME":      "nested is kept",
		".git/HEAD":       "ref",
		".DS_Store":       "x",
		"assets/site.css": "body{}",
	})
	files, err := collectSiteFiles(site)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range files {
		got = append(got, f.Rel)
	}
	want := map[string]bool{"index.html": true, "docs/CNAME": true, "assets/site.css": true}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for _, g := range got {
		if !want[g] {
			t.Fatalf("不该上传 %s（全部：%v）", g, got)
		}
	}
}

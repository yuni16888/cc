package main

import (
	"strings"
	"testing"
)

func TestA8DSHRegistryPath(t *testing.T) {
	env := func(key string) string {
		if key != "LOCALAPPDATA" {
			t.Fatalf("unexpected variable: %q", key)
		}
		return `C:\Users\测试\AppData\Local`
	}
	for _, tc := range []struct{ field, input, want string }{
		{"App Paths", `"D:\AI 工具\DeepSeek Harness.exe"`, `D:\AI 工具\DeepSeek Harness.exe`},
		{"InstallLocation", `"D:\Apps\DS\"`, `D:\Apps\DS\DeepSeek Harness.exe`},
		{"DisplayIcon", `"E:\AI,DS\DeepSeek Harness.exe", -1`, `E:\AI,DS\DeepSeek Harness.exe`},
		{"DisplayIcon", `C:/DS/deepseek harness.EXE,0`, `C:\DS\deepseek harness.EXE`},
		{"UninstallString", `"E:\DS\Uninstall DeepSeek Harness.exe"`, `E:\DS\DeepSeek Harness.exe`},
		{"InstallLocation", `%LocalAppData%\Programs\DeepSeek Harness`, `C:\Users\测试\AppData\Local\Programs\DeepSeek Harness\DeepSeek Harness.exe`},
		{"InstallLocation", `%PRIVATE_TOKEN%\DS`, ""},
		{"InstallLocation", `\\host\share\DS`, ""},
		{"InstallLocation", `\\?\C:\DS`, ""},
		{"InstallLocation", `C:\..\DS`, ""},
		{"InstallLocation", `C:relative`, ""},
		{"InstallLocation", `C:\DS:stream`, ""},
		{"DisplayIcon", `"D:\DS\DeepSeek Harness.exe",bad`, ""},
		{"App Paths", `D:\DS\DeepSeek Harness.exe --extra`, ""},
		{"App Paths", `D:\DS\Fake DeepSeek Harness.exe`, ""},
		{"UninstallString", `D:\DS\uninstaller.exe`, ""},
		{"UninstallString", `"D:\DS\Uninstall DeepSeek Harness.exe" /S`, ""},
	} {
		if got := dshRegistryPath(tc.input, tc.field, env); got != tc.want {
			t.Errorf("%q %q: got %q, want %q", tc.field, tc.input, got, tc.want)
		}
	}
}

func TestA8DSHRegistryUninstall(t *testing.T) {
	for _, product := range []string{"DeepSeek", "DeepSeek Harness Plugin", "Not DeepSeek Harness", "deepseek harness"} {
		match := strings.EqualFold(product, "DeepSeek Harness")
		got := dshRegistryUninstall(func(key string) string {
			if key == "DisplayName" {
				return product
			}
			if !match {
				t.Fatalf("read metadata of a different product %q", product)
			}
			switch key {
			case "InstallLocation":
				return `D:\本地应用`
			case "DisplayIcon":
				return `C:\Second\DeepSeek Harness.exe,0`
			case "UninstallString":
				return `C:\Unused\Other.exe`
			default:
				t.Fatalf("unexpected registry field: %s", key)
				return ""
			}
		}, nil)
		if (!match && len(got) != 0) || (match && (len(got) != 2 || got[0] != `D:\本地应用\DeepSeek Harness.exe` || got[1] != `C:\Second\DeepSeek Harness.exe`)) {
			t.Errorf("product %q: %q", product, got)
		}
	}
}

package data

import (
	"os"
	"os/exec"

	"github.com/ZhijieGears/gearkit/go/datapack/build"
)

const wasiSDK = "https://github.com/WebAssembly/wasi-sdk/releases/download/wasi-sdk-34/wasi-sdk-34.0-"

// Recipes are the Gear's raw files: lcms2.wasm, Little CMS built for WebAssembly.
func Recipes() map[string]build.Recipe {
	return map[string]build.Recipe{
		"lcms2": {File: &build.File{
			Name: "lcms2.wasm", Version: "2.20", License: "MIT",
			Attribution: "Little CMS 2.20 (https://github.com/mm2/Little-CMS, MIT), built for WebAssembly with wasi-sdk 34 by data/lcms2/build.sh",
			// Addresses as the GitHub releases lcms2.20 and wasi-sdk-34 list them; sha256 of the downloads (2026-12-05).
			Inputs: []build.Input{
				{
					Name: "lcms2", URL: "https://github.com/mm2/Little-CMS/releases/download/lcms2.20/lcms2-2.20.tar.gz",
					SHA256: "18ff5504fa9cc8a2b1f3591180d90ead16c8a2ea78e530523b46eab70e1ca6b9",
				},
				{
					Name: "wasi-sdk", Platform: "linux/amd64", URL: wasiSDK + "x86_64-linux.tar.gz",
					SHA256: "b761e3a0721dbae9c09a0059e5fdb2bf917d1b4a8a7b430fb3b5aafb0984b2c4",
				},
				{
					Name: "wasi-sdk", Platform: "linux/arm64", URL: wasiSDK + "arm64-linux.tar.gz",
					SHA256: "f7e243dff54d60bcc576e94d6166b69f410f2500ae4a9ceef34315be10e77971",
				},
				{
					Name: "wasi-sdk", Platform: "darwin/amd64", URL: wasiSDK + "x86_64-macos.tar.gz",
					SHA256: "87d27fa8adc68dee59bfbf2e22a6d34ef717c34d6bf1d8af2a56fc929d9ce0eb",
				},
				{
					Name: "wasi-sdk", Platform: "darwin/arm64", URL: wasiSDK + "arm64-macos.tar.gz",
					SHA256: "9c59398106b417f8f14913380fdf0097a8cc0ff4af9eb3ce0065a859e88d49e9",
				},
			},
			Build: func(inputs map[string]string, out string) error {
				cmd := exec.Command("bash", "data/lcms2/build.sh", inputs["lcms2"], inputs["wasi-sdk"], out) //nolint:gosec // the recipe's script and the inputs gearkit fetched by sha256
				cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
				return cmd.Run()
			},
			SHA256: "89fa0ac0ecd8087347ee62b4654f276a2ab231f7a630e1b1b5989fd5b3b42f76",
		}},
	}
}

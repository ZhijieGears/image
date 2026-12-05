package data

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ZhijieGears/gearkit/go/datapack/build"
)

const (
	wasiSDK  = "https://github.com/WebAssembly/wasi-sdk/releases/download/wasi-sdk-34/wasi-sdk-34.0-"
	rustDist = "https://static.rust-lang.org/dist/"
)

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
		"resvg": {File: &build.File{
			Name: "resvg.wasm", Version: "0.50.0", License: "Apache-2.0 OR MIT",
			Attribution: "resvg 0.50.0 (https://github.com/linebender/resvg, Apache-2.0 OR MIT) and the crates of data/resvg/Cargo.lock, built for WebAssembly with Rust 1.99.1 by data/resvg/build.sh",
			Inputs:      append(rustToolchain(), crates()...),
			Build: func(inputs map[string]string, out string) error {
				args := []string{"data/resvg/build.sh", out, inputs["rustc"], inputs["cargo"], inputs["rust-std"], inputs["rust-std-wasm32-wasip1"]}
				for _, c := range crates() {
					args = append(args, inputs[c.Name])
				}
				cmd := exec.Command("bash", args...) //nolint:gosec // the recipe's script and the inputs gearkit fetched by sha256
				cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
				return cmd.Run()
			},
			SHA256: "d2f8ac4ecadbd2accf98846aa42bf7bd60ec516e85a4c4266ad881331090e116",
		}},
	}
}

// rustToolchain is Rust 1.99.1 for each host and the standard library for wasm32-wasip1; sha256 as
// https://static.rust-lang.org/dist/ publishes them beside each archive (2026-12-05).
func rustToolchain() []build.Input {
	hosts := []struct{ platform, triple, rustc, cargo, std string }{
		{"linux/amd64", "x86_64-unknown-linux-gnu", "2ff05ff9c08a90861e7f6e4065b40a8b87463b4576186fd613871c3e37f2091f", "53f3521949404d595efb06a55c12c5658d4ed1c75566f33d3d514eaebe70bd8a", "109b074225bf5b9ea3820890876bfdf4ed161adbfaf94b2b4b5984c85ee5d958"},
		{"linux/arm64", "aarch64-unknown-linux-gnu", "acdcdfe09ae1f103aa9a2b7f88903a9588bc2e99288af10e6fbf5514e2e49f25", "5156832e0c1254e9b49a79edabdc6d4c35f32f8fc1cf3ca700f268ff96087ab0", "e25668477083d6a9ddb87b9beb9c00742225f38233ccb4bfba3afa7a07427f52"},
		{"darwin/amd64", "x86_64-apple-darwin", "203feef2c2165d7dda1f30ccf75590f72a6abc52ce259ed1c418de84a6887698", "6636dabcec164909d1c6eb9e2c596148787c84f7d3a02ff68a141569077f80b5", "484d5b88b424ddd29df196e1eb9420c8335bb5fac90a3c37140253345a8c65c4"},
		{"darwin/arm64", "aarch64-apple-darwin", "23948a0a9c162fd2952defb3fb0462c44e8fcfd1a4ab8a274a1e1bdb2cf810a3", "685e563d94db1f003ffa5f5831439eec02569b9950b69867953c8213269c1eaf", "fe79d6ab5a0321de26463999d8c112b8ad3eafbcbcf822d66a2300b45dde1031"},
	}
	in := []build.Input{{
		Name: "rust-std-wasm32-wasip1", URL: rustDist + "rust-std-1.99.1-wasm32-wasip1.tar.xz",
		SHA256: "d498fbff3fd032f2f5fabc299e5cbf7bc9d64abac6e389fc1a315b69821b48c4",
	}}
	for _, h := range hosts {
		in = append(in,
			build.Input{Name: "rustc", Platform: h.platform, URL: rustDist + "rustc-1.99.1-" + h.triple + ".tar.xz", SHA256: h.rustc},
			build.Input{Name: "cargo", Platform: h.platform, URL: rustDist + "cargo-1.99.1-" + h.triple + ".tar.xz", SHA256: h.cargo},
			build.Input{Name: "rust-std", Platform: h.platform, URL: rustDist + "rust-std-1.99.1-" + h.triple + ".tar.xz", SHA256: h.std},
		)
	}
	return in
}

// crates gives every crate data/resvg/Cargo.lock pins from crates.io, with the checksum Cargo records: the sha256 of
// the .crate file (https://doc.rust-lang.org/cargo/reference/registry-index.html).
func crates() []build.Input {
	b, err := os.ReadFile(filepath.Join("data", "resvg", "Cargo.lock"))
	if err != nil {
		return nil
	}
	var out []build.Input
	var name, version string
	for line := range strings.Lines(string(b)) {
		k, v, ok := strings.Cut(strings.TrimSpace(line), " = ")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"`)
		switch k {
		case "name":
			name = v
		case "version":
			version = v
		case "checksum":
			out = append(out, build.Input{
				Name:   "crate-" + name + "-" + version,
				URL:    "https://static.crates.io/crates/" + name + "/" + name + "-" + version + ".crate",
				SHA256: v,
			})
		}
	}
	return out
}

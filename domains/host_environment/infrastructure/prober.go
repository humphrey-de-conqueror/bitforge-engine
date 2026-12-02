package infrastructure

import (
	"context"
	"strings"

	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
)

type binaryProbeDef struct {
	id       string
	name     string
	category string
	binaries []string
}

var standardProbes = []binaryProbeDef{
	{id: "gcc-arm", name: "ARM Cross-Compiler (gcc / ld)", category: "Toolchain & Compilers", binaries: []string{"arm-none-linux-gnueabihf-gcc", "aarch64-linux-gnu-gcc", "arm-none-eabi-gcc"}},
	{id: "gcc-xtensa", name: "Xtensa ESP32 Toolchain", category: "Toolchain & Compilers", binaries: []string{"xtensa-esp32s3-elf-gcc"}},
	{id: "gdb", name: "Multi-Arch GDB", category: "Toolchain & Compilers", binaries: []string{"gdb-multiarch", "arm-none-eabi-gdb"}},
	{id: "buildroot", name: "Buildroot", category: "Build Engines & SDKs", binaries: []string{"make"}},
	{id: "yocto", name: "Yocto Project / BitBake", category: "Build Engines & SDKs", binaries: []string{"bitbake"}},
	{id: "west", name: "West + CMake (Zephyr / nRF)", category: "Build Engines & SDKs", binaries: []string{"west"}},
	{id: "espidf", name: "ESP-IDF / PlatformIO CLI", category: "Build Engines & SDKs", binaries: []string{"idf.py", "pio"}},
	{id: "dtc", name: "Device Tree Compiler (dtc)", category: "Boot & Device Tree", binaries: []string{"dtc"}},
	{id: "uboot-tools", name: "U-Boot mkimage / imgtool", category: "Boot & Device Tree", binaries: []string{"mkimage", "imgtool"}},
	{id: "qemu", name: "QEMU System Emulator", category: "Flashers, Debug & Hardware", binaries: []string{"qemu-system-aarch64", "qemu-system-arm"}},
	{id: "stlink", name: "ST-Link / OpenOCD Probe", category: "Flashers, Debug & Hardware", binaries: []string{"openocd", "st-flash"}},
	{id: "jlink", name: "SEGGER J-Link Commander", category: "Flashers, Debug & Hardware", binaries: []string{"JLinkExe"}},
	{id: "esptool", name: "esptool / dfu-util / fastboot", category: "Flashers, Debug & Hardware", binaries: []string{"dfu-util", "fastboot", "esptool.py"}},
}

// ProbeWithRunner inspects binary availability cleanly (reporting Missing without install guides).
func ProbeWithRunner(ctx context.Context, runner ports.ProcessRunner) ([]v1.ToolProbe, bool) {
	results := make([]v1.ToolProbe, 0, len(standardProbes))
	for _, def := range standardProbes {
		var foundPath, foundBin string
		for _, bin := range def.binaries {
			if p, err := runner.LookPath(ctx, bin); err == nil && p != "" {
				foundPath = p
				foundBin = bin
				break
			}
		}
		if foundPath != "" {
			results = append(results, v1.ToolProbe{
				ID:        def.id,
				Name:      def.name,
				Category:  def.category,
				Available: true,
				Version:   "Detected (" + foundBin + ")",
				Location:  foundPath,
			})
		} else {
			results = append(results, v1.ToolProbe{
				ID:        def.id,
				Name:      def.name,
				Category:  def.category,
				Available: false,
				Version:   "Missing",
				Location:  strings.Join(def.binaries, " / ") + " not found",
			})
		}
	}

	_, dockerErr := runner.LookPath(ctx, "docker")
	_, podmanErr := runner.LookPath(ctx, "podman")
	containerReady := dockerErr == nil || podmanErr == nil

	return results, containerReady
}
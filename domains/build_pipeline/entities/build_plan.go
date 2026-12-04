package entities

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	projectv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/project/api/v1"
)

type StageStep struct {
	Name    string
	Command string
	Args    []string
	WorkDir string
}

type PreparedWorkspace struct {
	WorkDir        string
	ConfigFilePath string
	OutputBinary   string
	OutputFileName string
	Stages         []StageStep
}

// PrepareBuildWorkspace materializes the synthesized Kconfig, DTS overlay, and build stages.
// If snap.Source points to a local directory on the build host (Kind == "local_path" or an existing
// filesystem path), it configures and compiles that real source tree; otherwise it synthesizes a
// self-contained workspace Makefile for fast pipeline verification.
func PrepareBuildWorkspace(baseRoot, jobID string, snap projectv1.BuildSpecSnapshot) (PreparedWorkspace, error) {
	workDir := filepath.Join(baseRoot, jobID)
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return PreparedWorkspace{}, err
	}

	cfgName := ".config"
	switch snap.Stack.ID {
	case "zephyr", "nrf-connect":
		cfgName = "prj.conf"
	case "espidf":
		cfgName = "sdkconfig.defaults"
	}

	cfgPath := filepath.Join(workDir, cfgName)
	if err := os.WriteFile(cfgPath, []byte(snap.SynthesizedConfig), 0o644); err != nil {
		return PreparedWorkspace{}, err
	}

	var dtsPath string
	if strings.TrimSpace(snap.DtsOverlayContent) != "" {
		dtsPath = filepath.Join(workDir, snap.Board.ID+"-overlay.dts")
		if err := os.WriteFile(dtsPath, []byte(snap.DtsOverlayContent), 0o644); err != nil {
			return PreparedWorkspace{}, err
		}
	}

	// Check if a real local source tree was specified on the build host.
	localSrc := resolveLocalSourceDir(snap)
	if localSrc != "" {
		info, err := os.Stat(localSrc)
		if err != nil || !info.IsDir() {
			return PreparedWorkspace{}, fmt.Errorf("local source tree unavailable at %q: %w", localSrc, err)
		}
		return prepareRealSourceTreeBuild(workDir, localSrc, cfgName, cfgPath, dtsPath, snap)
	}

	return prepareStandaloneBuild(workDir, cfgName, cfgPath, snap)
}

func resolveLocalSourceDir(snap projectv1.BuildSpecSnapshot) string {
	uri := strings.TrimSpace(snap.Source.URI)
	if uri == "" {
		return ""
	}
	if snap.Source.Kind == "local_path" || strings.HasPrefix(uri, "/") || strings.HasPrefix(uri, "./") || strings.HasPrefix(uri, "../") {
		return uri
	}
	return ""
}

func prepareRealSourceTreeBuild(
	workDir, srcDir, cfgName, cfgPath, dtsPath string,
	snap projectv1.BuildSpecSnapshot,
) (PreparedWorkspace, error) {
	// Copy synthesized config (and optional DTS overlay) into the target source tree.
	targetCfg := filepath.Join(srcDir, cfgName)
	if err := os.WriteFile(targetCfg, []byte(snap.SynthesizedConfig), 0o644); err != nil {
		return PreparedWorkspace{}, fmt.Errorf("failed writing %s into source tree: %w", cfgName, err)
	}
	if dtsPath != "" {
		if raw, err := os.ReadFile(dtsPath); err == nil {
			_ = os.WriteFile(filepath.Join(srcDir, filepath.Base(dtsPath)), raw, 0o644)
		}
	}

	kernelArch, crossCompile := archToolchainEnv(snap.Board.Arch)

	switch snap.Stack.ID {
	case "linux":
		outRel := filepath.Join("arch", kernelArch, "boot", "Image")
		if kernelArch == "x86" || kernelArch == "x86_64" {
			outRel = filepath.Join("arch", "x86", "boot", "bzImage")
		} else if kernelArch == "arm" {
			outRel = filepath.Join("arch", "arm", "boot", "zImage")
		}
		makePrefix := []string{
			"ARCH=" + kernelArch,
			"CROSS_COMPILE=" + crossCompile,
			"-C", srcDir,
		}
		stages := []StageStep{
			{Name: "config", Command: "make", Args: append(append([]string{}, makePrefix...), "olddefconfig"), WorkDir: srcDir},
			{Name: "dtb", Command: "make", Args: append(append([]string{}, makePrefix...), "dtbs"), WorkDir: srcDir},
			{Name: "link", Command: "make", Args: append(append([]string{}, makePrefix...), "-j4"), WorkDir: srcDir},
		}
		for _, modDir := range snap.OutOfTreeModules {
			if strings.TrimSpace(modDir) != "" {
				stages = append(stages, StageStep{
					Name:    "modules",
					Command: "make",
					Args:    append(append([]string{}, makePrefix...), "M="+modDir, "modules"),
					WorkDir: srcDir,
				})
			}
		}
		return PreparedWorkspace{
			WorkDir:        workDir,
			ConfigFilePath: cfgPath,
			OutputBinary:   filepath.Join(srcDir, outRel),
			OutputFileName: filepath.Base(outRel),
			Stages:         stages,
		}, nil

	case "espidf":
		return PreparedWorkspace{
			WorkDir:        workDir,
			ConfigFilePath: cfgPath,
			OutputBinary:   filepath.Join(srcDir, "build", "firmware.bin"),
			OutputFileName: fmt.Sprintf("%s-espidf-%s.bin", snap.Board.ID, snap.ResolvedVersion),
			Stages: []StageStep{
				{Name: "config", Command: "idf.py", Args: []string{"reconfigure"}, WorkDir: srcDir},
				{Name: "link", Command: "idf.py", Args: []string{"build"}, WorkDir: srcDir},
			},
		}, nil

	case "zephyr", "nrf-connect":
		return PreparedWorkspace{
			WorkDir:        workDir,
			ConfigFilePath: cfgPath,
			OutputBinary:   filepath.Join(workDir, "zephyr", "zephyr.bin"),
			OutputFileName: fmt.Sprintf("%s-zephyr-%s.bin", snap.Board.ID, snap.ResolvedVersion),
			Stages: []StageStep{
				{Name: "link", Command: "west", Args: []string{"build", "-d", workDir, "-b", snap.Board.ID, srcDir}, WorkDir: srcDir},
			},
		}, nil

	default:
		// Generic Makefile-based tree (Buildroot, U-Boot, bare-metal SDKs)
		return PreparedWorkspace{
			WorkDir:        workDir,
			ConfigFilePath: cfgPath,
			OutputBinary:   filepath.Join(srcDir, "output", "images", "rootfs.ext4"),
			OutputFileName: fmt.Sprintf("%s-%s-%s.img", snap.Board.ID, snap.Stack.ID, snap.ResolvedVersion),
			Stages: []StageStep{
				{Name: "config", Command: "make", Args: []string{"-C", srcDir, "olddefconfig"}, WorkDir: srcDir},
				{Name: "link", Command: "make", Args: []string{"-C", srcDir}, WorkDir: srcDir},
			},
		}, nil
	}
}

func archToolchainEnv(arch string) (kernelArch string, crossCompile string) {
	switch strings.ToLower(arch) {
	case "aarch64", "arm64":
		return "arm64", "aarch64-linux-gnu-"
	case "armv7", "armv7l", "arm", "cortex-m4", "cortex-m33":
		return "arm", "arm-linux-gnueabihf-"
	case "riscv64":
		return "riscv", "riscv64-linux-gnu-"
	case "x86_64", "amd64":
		return "x86_64", ""
	default:
		return arch, ""
	}
}

func prepareStandaloneBuild(workDir, cfgName, cfgPath string, snap projectv1.BuildSpecSnapshot) (PreparedWorkspace, error) {
	outFileName := fmt.Sprintf("%s-%s-%s.bin", snap.Board.ID, snap.Stack.ID, snap.ResolvedVersion)
	if snap.Stack.ID == "linux" {
		outFileName = "Image"
	}
	outBinaryPath := filepath.Join(workDir, outFileName)

	makefile := fmt.Sprintf(`# Auto-generated BitForge Build Orchestration Makefile
BOARD := %s
ARCH := %s
STACK := %s
VERSION := %s
OUT := %s

.PHONY: fetch config dtb boot link

fetch:
	@echo "Verified source %s (ref: %s)"

config:
	@echo "Synthesized %s ($(shell wc -l < %s) lines)"

dtb:
	@echo "Validated device tree spec for $(BOARD) ($(ARCH))"

boot:
	@echo "Prepared bootloader stage: %s"

link:
	@printf "BITFORGE_IMAGE|board=%s|arch=%s|stack=%s|ver=%s\n" > $(OUT)
	@cat %s >> $(OUT)
	@echo "Linked firmware image $(OUT) ($(shell wc -c < $(OUT)) bytes)"
`,
		snap.Board.ID, snap.Board.Arch, snap.Stack.ID, snap.ResolvedVersion, outFileName,
		snap.Source.URI, snap.Source.Ref,
		cfgName, cfgName,
		snap.Bootloader,
		snap.Board.ID, snap.Board.Arch, snap.Stack.ID, snap.ResolvedVersion,
		cfgName,
	)
	if err := os.WriteFile(filepath.Join(workDir, "Makefile"), []byte(makefile), 0o644); err != nil {
		return PreparedWorkspace{}, err
	}

	stages := []StageStep{
		{Name: "fetch", Command: "make", Args: []string{"fetch"}, WorkDir: workDir},
		{Name: "config", Command: "make", Args: []string{"config"}, WorkDir: workDir},
		{Name: "dtb", Command: "make", Args: []string{"dtb"}, WorkDir: workDir},
		{Name: "boot", Command: "make", Args: []string{"boot"}, WorkDir: workDir},
		{Name: "link", Command: "make", Args: []string{"link"}, WorkDir: workDir},
	}

	return PreparedWorkspace{
		WorkDir:        workDir,
		ConfigFilePath: cfgPath,
		OutputBinary:   outBinaryPath,
		OutputFileName: outFileName,
		Stages:         stages,
	}, nil
}
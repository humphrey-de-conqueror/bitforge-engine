package repositories

import (
	"errors"

	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog/api/v1"
)

type CatalogRepository interface {
	AllBoards() []v1.BoardSpec
	FindBoard(id string) (v1.BoardSpec, error)
	AllPlugins() []v1.StackPlugin
	FindPlugin(id string) (v1.StackPlugin, error)
}

type BuiltinCatalog struct {
	boards  []v1.BoardSpec
	plugins []v1.StackPlugin
}

func NewBuiltinCatalog() *BuiltinCatalog {
	return &BuiltinCatalog{
		boards: []v1.BoardSpec{
			{
				ID:                "rpi4b",
				Name:              "Raspberry Pi 4 Model B",
				Arch:              "aarch64",
				TargetTriple:      "aarch64-linux-gnu",
				CPU:               "BCM2711 Cortex-A72 (4x 1.8GHz)",
				Flash:             "SD / eMMC (32GB)",
				RAM:               "4 GB LPDDR4",
				PinHighlights:     "40-pin GPIO • UART0 (GPIO14/15) • SPI0 • I2C1 • GbE",
				DefaultBootloader: "U-Boot + RPi EEPROM",
				DefaultFlasher:    "rpi-ssh",
				QemuCommand:       "qemu-system-aarch64 -M raspi4b",
				DefaultPartitions: []v1.PartitionSlot{
					{Name: "boot0 / U-Boot", OffsetHex: "0x00000000", Size: "64 MB"},
					{Name: "rootfs_a", OffsetHex: "0x04000000", Size: "2 GB"},
					{Name: "rootfs_b (OTA)", OffsetHex: "0x84000000", Size: "2 GB"},
				},
			},
			{
				ID:                "stm32f407",
				Name:              "STM32F407VG Discovery",
				Arch:              "arm-cortex-m4",
				TargetTriple:      "arm-none-eabi",
				CPU:               "Cortex-M4F @ 168MHz",
				Flash:             "1 MB Internal Flash",
				RAM:               "192 KB SRAM",
				PinHighlights:     "PA9/PA10 USART1 • PB6/PB7 I2C1 • SWD (PA13/PA14)",
				DefaultBootloader: "MCUboot",
				DefaultFlasher:    "stlink",
				QemuCommand:       "qemu-system-arm -M netduinoplus2",
			},
			{
				ID:                "esp32s3",
				Name:              "ESP32-S3-DevKitC-1",
				Arch:              "xtensa-esp32s3",
				TargetTriple:      "xtensa-esp32s3-elf",
				CPU:               "Dual-Core LX7 @ 240MHz",
				Flash:             "8 MB QSPI Flash",
				RAM:               "512 KB SRAM + 8MB PSRAM",
				PinHighlights:     "45 GPIOs • USB-OTG • Wi-Fi 4 + BLE 5.0",
				DefaultBootloader: "ESP-IDF 2nd Stage",
				DefaultFlasher:    "esptool",
				QemuCommand:       "qemu-system-xtensa -M esp32s3",
			},
			{
				ID:                "nrf52840",
				Name:              "Nordic nRF52840 DK",
				Arch:              "arm-cortex-m4",
				TargetTriple:      "arm-none-eabi",
				CPU:               "Cortex-M4F @ 64MHz",
				Flash:             "1 MB Flash",
				RAM:               "256 KB RAM",
				PinHighlights:     "BLE 5.3 / Thread / Zigbee • NFC • QSPI",
				DefaultBootloader: "MCUboot (Dual-Bank)",
				DefaultFlasher:    "jlink",
				QemuCommand:       "qemu-system-arm -M nrf52840-dk",
			},
			{
				ID:                "rp2040",
				Name:              "Raspberry Pi Pico (RP2040)",
				Arch:              "arm-cortex-m0+",
				TargetTriple:      "arm-none-eabi",
				CPU:               "Dual Cortex-M0+ @ 133MHz",
				Flash:             "2 MB QSPI Flash",
				RAM:               "264 KB SRAM",
				PinHighlights:     "26 GPIOs • 2x PIO Blocks • USB UF2",
				DefaultBootloader: "RP2040 Bootrom (UF2)",
				DefaultFlasher:    "dfu-util",
				QemuCommand:       "qemu-system-arm -M lm3s6965evb",
			},
			{
				ID:                "qemu-virt",
				Name:              "QEMU Generic Virt Target",
				Arch:              "aarch64",
				TargetTriple:      "aarch64-linux-gnu",
				CPU:               "Cortex-A57 Virtual SMP",
				Flash:             "VirtIO Block (64MB)",
				RAM:               "512 MB Virtual RAM",
				PinHighlights:     "PL011 UART • VirtIO-Net • VirtIO-RNG",
				DefaultBootloader: "Direct Kernel Boot",
				DefaultFlasher:    "qemu",
				QemuCommand:       "qemu-system-aarch64 -M virt -cpu cortex-a57",
			},
		},
		plugins: []v1.StackPlugin{
			{
				ID:              "linux",
				Name:            "Linux Kernel",
				Family:          v1.FamilyLinux,
				Tagline:         "Mainline & LTS monolithic POSIX kernel with MMU and Device Tree.",
				Versions:        []string{"6.12.4 (LTS)", "6.6.58 (LTS)", "6.1.115 (LTS)", "5.15.168 (LTS)", "5.1.0"},
				DefaultVersion:  "6.6.58 (LTS)",
				DefaultSource:   v1.ResourceSource{Mode: "mirror", URI: "https://cdn.kernel.org/pub/linux/kernel/v6.x/", Ref: "v6.6.58"},
				ConfigFormat:    ".config / defconfig",
				RequiredProbeID: "buildroot",
			},
			{
				ID:              "zephyr",
				Name:            "Zephyr RTOS",
				Family:          v1.FamilyRTOS,
				Tagline:         "Kconfig + Devicetree RTOS for ARM Cortex-M, RISC-V, and MPUs.",
				Versions:        []string{"4.0.0", "3.7.0 (LTS)", "3.6.0"},
				DefaultVersion:  "3.7.0 (LTS)",
				DefaultSource:   v1.ResourceSource{Mode: "git", URI: "https://github.com/zephyrproject-rtos/zephyr.git", Ref: "v3.7.0"},
				ConfigFormat:    "prj.conf",
				RequiredProbeID: "west",
			},
			{
				ID:              "freertos",
				Name:            "FreeRTOS",
				Family:          v1.FamilyRTOS,
				Tagline:         "Deterministic preemptive micro-kernel for constrained microcontrollers.",
				Versions:        []string{"11.1.0", "10.6.2", "10.5.1"},
				DefaultVersion:  "11.1.0",
				DefaultSource:   v1.ResourceSource{Mode: "git", URI: "https://github.com/FreeRTOS/FreeRTOS-Kernel.git", Ref: "V11.1.0"},
				ConfigFormat:    "FreeRTOSConfig.h",
				RequiredProbeID: "gcc-arm",
			},
			{
				ID:              "espidf",
				Name:            "ESP-IDF",
				Family:          v1.FamilyMCUSDK,
				Tagline:         "Espressif official IoT framework for ESP32 / S3 / C3 / C6.",
				Versions:        []string{"v5.3.1", "v5.2.3", "v5.1.4 (LTS)"},
				DefaultVersion:  "v5.3.1",
				DefaultSource:   v1.ResourceSource{Mode: "git", URI: "https://github.com/espressif/esp-idf.git", Ref: "v5.3.1"},
				ConfigFormat:    "sdkconfig",
				RequiredProbeID: "espidf",
			},
			{
				ID:              "stm32cube",
				Name:            "STM32Cube HAL",
				Family:          v1.FamilyMCUSDK,
				Tagline:         "ST bare-metal & RTOS HAL for STM32F4/H7/U5.",
				Versions:        []string{"v1.28.0 (F4)", "v1.11.2 (H7)", "v1.5.0 (U5)"},
				DefaultVersion:  "v1.28.0 (F4)",
				DefaultSource:   v1.ResourceSource{Mode: "git", URI: "https://github.com/STMicroelectronics/STM32CubeF4.git", Ref: "v1.28.0"},
				ConfigFormat:    "stm32f4xx_hal_conf.h",
				RequiredProbeID: "gcc-arm",
			},
			{
				ID:              "nrf-connect",
				Name:            "nRF Connect SDK",
				Family:          v1.FamilyMCUSDK,
				Tagline:         "Nordic SDK for BLE, Thread, Zigbee, and Matter.",
				Versions:        []string{"v2.8.0", "v2.7.0", "v2.6.1"},
				DefaultVersion:  "v2.8.0",
				DefaultSource:   v1.ResourceSource{Mode: "git", URI: "https://github.com/nrfconnect/sdk-nrf.git", Ref: "v2.8.0"},
				ConfigFormat:    "prj.conf",
				RequiredProbeID: "west",
			},
			{
				ID:              "platformio",
				Name:            "PlatformIO / Arduino",
				Family:          v1.FamilyMCUSDK,
				Tagline:         "Cross-platform MCU ecosystem supporting 1,000+ boards.",
				Versions:        []string{"Core 6.1.16", "Arduino-ESP32 3.0.5"},
				DefaultVersion:  "Core 6.1.16",
				DefaultSource:   v1.ResourceSource{Mode: "local", URI: "~/.platformio/packages", Ref: "stable"},
				ConfigFormat:    "platformio.ini",
				RequiredProbeID: "espidf",
			},
			{
				ID:              "pico-sdk",
				Name:            "Raspberry Pi Pico SDK",
				Family:          v1.FamilyMCUSDK,
				Tagline:         "C/C++ SDK with PIO state machines for RP2040 and RP2350.",
				Versions:        []string{"2.0.0", "1.5.1"},
				DefaultVersion:  "2.0.0",
				DefaultSource:   v1.ResourceSource{Mode: "git", URI: "https://github.com/raspberrypi/pico-sdk.git", Ref: "2.0.0"},
				ConfigFormat:    "CMakeLists.txt",
				RequiredProbeID: "gcc-arm",
			},
		},
	}
}

func (c *BuiltinCatalog) AllBoards() []v1.BoardSpec { return c.boards }

func (c *BuiltinCatalog) FindBoard(id string) (v1.BoardSpec, error) {
	for _, b := range c.boards {
		if b.ID == id {
			return b, nil
		}
	}
	return v1.BoardSpec{}, errors.New("board not found in catalog")
}

func (c *BuiltinCatalog) AllPlugins() []v1.StackPlugin { return c.plugins }

func (c *BuiltinCatalog) FindPlugin(id string) (v1.StackPlugin, error) {
	for _, p := range c.plugins {
		if p.ID == id {
			return p, nil
		}
	}
	return v1.StackPlugin{}, errors.New("stack plugin not found in catalog")
}
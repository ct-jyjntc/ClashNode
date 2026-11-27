APP_NAME   := ClashNode
APP_ID     := com.clashnode.app
VERSION    ?= 0.2.0
ARCH       := $(shell go env GOARCH)
WINDOWS_ARCH ?= amd64
MACOS_MIN  ?= 12.0
BUILD_DIR  := build
DIST_DIR   := dist
BIN        := $(BUILD_DIR)/$(APP_NAME)
APP        := $(DIST_DIR)/$(APP_NAME).app
DMG        := $(DIST_DIR)/$(APP_NAME)-$(VERSION)-$(ARCH).dmg
LDFLAGS    := -s -w -X main.version=$(VERSION)
MACOS_CGO_FLAGS := -mmacosx-version-min=$(MACOS_MIN)

.PHONY: build app dmg dev test windows clean

build:
	@mkdir -p "$(BUILD_DIR)"
	CGO_ENABLED=1 \
	CGO_CFLAGS="$(MACOS_CGO_FLAGS)" \
	CGO_LDFLAGS="$(MACOS_CGO_FLAGS)" \
	go build -tags production -trimpath -ldflags "$(LDFLAGS)" -o "$(BIN)" .

app: build
	@rm -rf "$(APP)"
	@mkdir -p "$(APP)/Contents/MacOS" "$(APP)/Contents/Resources"
	@cp "$(BIN)" "$(APP)/Contents/MacOS/$(APP_NAME)"
	@cp resources/icons/icon.icns "$(APP)/Contents/Resources/icon.icns"
	@sed 's/@VERSION@/$(VERSION)/g' packaging/darwin/Info.plist > "$(APP)/Contents/Info.plist"
	@printf 'APPL????' > "$(APP)/Contents/PkgInfo"
	@codesign --force --deep --sign - "$(APP)"
	@echo "  $(APP)"

dmg: app
	@rm -rf "$(BUILD_DIR)/dmg"
	@mkdir -p "$(BUILD_DIR)/dmg"
	@cp -R "$(APP)" "$(BUILD_DIR)/dmg/"
	@ln -sfn /Applications "$(BUILD_DIR)/dmg/Applications"
	diskutil image create from --volumeName "$(APP_NAME)" --format UDZO "$(BUILD_DIR)/dmg" "$(DMG)"
	@echo "  $(DMG)"

dev:
	go run -tags production .

test:
	go test ./...

windows:
	@mkdir -p "$(DIST_DIR)"
	CGO_ENABLED=0 GOOS=windows GOARCH=$(WINDOWS_ARCH) \
	go build -tags production -trimpath \
		-ldflags "$(LDFLAGS) -H windowsgui" \
		-o "$(DIST_DIR)/$(APP_NAME)-$(VERSION)-windows-$(WINDOWS_ARCH).exe" .

clean:
	rm -rf "$(BUILD_DIR)/$(APP_NAME)" "$(BUILD_DIR)/dmg" "$(DIST_DIR)"

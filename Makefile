APP := release/Atoe.app/Contents
NODE := node-v26.15.1-win-x64
.PHONY: mac windows portable
mac:
	mkdir -p $(APP)/MacOS $(APP)/Resources
	cp Info.plist $(APP)/
	cp branding/poepsik.png branding/Poepsik.icns branding/POEPSIK-LICENSE.txt game/THREE-LICENSE.txt $(APP)/Resources/
	go build -trimpath -ldflags="-s -w" -o $(APP)/MacOS/Atoe .
	codesign --force --sign - release/Atoe.app
	codesign --verify --strict release/Atoe.app

windows:
	mkdir -p release
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui" -o release/Atoe.exe .

release/node.zip:
	mkdir -p release
	curl -fSL https://nodejs.org/dist/v26.15.1/$(NODE).zip -o $@.part
	mv $@.part $@

portable: windows release/node.zip
	echo "d2547f11d5f9b9d227c73ae32ce7c47ea9acfdf1fe77421268909c5e0c37de1e  release/node.zip" | shasum -a 256 -c -
	mkdir -p release/Atoe/runtime
	cp release/Atoe.exe LICENSE branding/POEPSIK-LICENSE.txt game/THREE-LICENSE.txt release/Atoe/
	unzip -p release/node.zip $(NODE)/node.exe > release/Atoe/runtime/node.exe
	unzip -p release/node.zip $(NODE)/LICENSE > release/Atoe/runtime/LICENSE
	cd release && zip -q -FS Atoe-Windows-x64.zip Atoe/Atoe.exe Atoe/LICENSE Atoe/POEPSIK-LICENSE.txt Atoe/THREE-LICENSE.txt Atoe/runtime/node.exe Atoe/runtime/LICENSE

.PHONY: icons
icons:
	mkdir -p release/Poepsik.iconset
	swift -module-cache-path release/swift-cache branding/icons.swift
	iconutil -c icns release/Poepsik.iconset -o branding/Poepsik.icns
	go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico release/Poepsik.ico -o poepsik_windows_amd64.syso

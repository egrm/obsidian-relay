LABEL    := md.obsidian.relay
INSTALL  := $(HOME)/.local/bin
PLIST    := $(HOME)/Library/LaunchAgents/$(LABEL).plist
LOGDIR   := $(HOME)/.local/log
UID      := $(shell id -u)

.PHONY: build universal install uninstall clean

build:
	mkdir -p bin
	go build -o bin/obsidian         ./cmd/obsidian
	go build -o bin/obsidian-handler ./cmd/obsidian-handler

universal:
	mkdir -p bin
	GOARCH=amd64 go build -o bin/obsidian-amd64         ./cmd/obsidian
	GOARCH=arm64 go build -o bin/obsidian-arm64         ./cmd/obsidian
	lipo -create -output bin/obsidian bin/obsidian-amd64 bin/obsidian-arm64
	GOARCH=amd64 go build -o bin/obsidian-handler-amd64 ./cmd/obsidian-handler
	GOARCH=arm64 go build -o bin/obsidian-handler-arm64 ./cmd/obsidian-handler
	lipo -create -output bin/obsidian-handler bin/obsidian-handler-amd64 bin/obsidian-handler-arm64

install: build
	-launchctl bootout gui/$(UID)/$(LABEL) 2>/dev/null
	mkdir -p $(INSTALL) $(LOGDIR)
	cp bin/obsidian         $(INSTALL)/obsidian
	cp bin/obsidian-handler $(INSTALL)/obsidian-handler
	sed -e 's|{{HANDLER}}|$(INSTALL)/obsidian-handler|g' \
	    -e 's|{{HOME}}|$(HOME)|g' \
	    -e 's|{{USER}}|$(shell id -un)|g' \
	    launchd/$(LABEL).plist.tmpl > $(PLIST)
	launchctl bootstrap gui/$(UID) $(PLIST)

uninstall:
	-launchctl bootout gui/$(UID)/$(LABEL) 2>/dev/null
	rm -f $(PLIST) $(INSTALL)/obsidian $(INSTALL)/obsidian-handler

clean:
	rm -rf bin

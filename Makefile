BINARY := grove
PREFIX ?= $(HOME)/.local
BINDIR := $(PREFIX)/bin
SUPDIR := $(or $(XDG_CONFIG_HOME),$(HOME)/.config)/sup/tools.d

.PHONY: build install vet test clean

build:
	go build -o bin/$(BINARY) ./cmd/grove

install: build
	install -d $(BINDIR) $(SUPDIR)
	install -m 0755 bin/$(BINARY) $(BINDIR)/$(BINARY)
	@printf '{\n  "name": "grove",\n  "check": "grove update --check",\n  "update": "grove update"\n}\n' > $(SUPDIR)/grove.json
	@echo "Installed $(BINARY) -> $(BINDIR)/$(BINARY)"
	@echo "Source shell/grove.bash (bash/zsh) or shell/grove.fish (fish) for the cd-wrapper."
	@echo "Source shell/grove-completion.* for tab completion."

vet:
	go vet ./...

test:
	go test ./...

clean:
	rm -rf bin

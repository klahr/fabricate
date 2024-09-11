PROJECTS := fabricate
BIN_DIR := bin
GO_CMD := go build
INSTALL_BIN_DIR := /usr/bin

.PHONY: all clean install uninstall fabricate

all: $(PROJECTS)

fabricate: $(wildcard *.go)
	mkdir -p $(BIN_DIR)
	$(GO_CMD) -o $(BIN_DIR)/$@

clean:
	rm -f $(BIN_DIR)/*

install:
	cp $(BIN_DIR)/fabricate $(INSTALL_BIN_DIR)

uninstall:
	rm -f $(INSTALL_BIN_DIR)/fabricate

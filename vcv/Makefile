# The metaMPC VCV Rack plugin (Rack 2). metapack builds it: make RACK_DIR=<Rack SDK> SLUG=metaMPC VERSION=<version>
# (SLUG and VERSION on the command line, so the SDK's plugin.mk does not need jq).
RACK_DIR ?= ../..

FLAGS +=
CFLAGS +=
CXXFLAGS +=
LDFLAGS +=

SOURCES += $(wildcard src/*.cpp)

DISTRIBUTABLES += res
DISTRIBUTABLES += $(wildcard LICENSE*)

include $(RACK_DIR)/plugin.mk

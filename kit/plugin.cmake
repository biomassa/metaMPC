# metaMPC brand-pack kit: stands in for the MetaModule plugin SDK's plugin.cmake.
#
# A brand's own CMakeLists.txt includes ${METAMODULE_SDK_DIR}/plugin.cmake and calls create_plugin(). With
# METAMODULE_SDK_DIR set to this folder, the brand is built for metaMPC instead of the MetaModule:
#   - aarch64 Linux, glibc 2.31 (MPC OS Gen2) with Zig (toolchain-aarch64.cmake, ZIG = the Zig command);
#   - the brand's code against 4ms's plugin SDK headers at the commit metaMPC is built from (metamodule-plugin-sdk/);
#   - linked into <Brand>.so against lib/metampc.so (a stub of metaMPC's exported module API), so the pack names
#     metampc.so as DT_NEEDED and every API symbol it uses is checked at link time (--no-undefined);
#   - only init() exported, as on the MetaModule.
# The pack goes to <out>/<Brand>/: <Brand>.so, pack.json, and the brand's assets except images (metaMPC draws no panels).
# <out> is METAMPC_PACK_OUT if set, else create_plugin()'s DESTINATION.
#
# Optional cache variables for pack.json (metapack sets them): PACK_VERSION (default: plugin.json "version"),
# PACK_SOURCE_REPO, PACK_SOURCE_COMMIT, PACK_LICENSES (a ;-list; default: plugin.json "license").
cmake_minimum_required(VERSION 3.22)

set(METAMPC_KIT_DIR ${CMAKE_CURRENT_LIST_DIR})
if (NOT CMAKE_TOOLCHAIN_FILE)
	set(CMAKE_TOOLCHAIN_FILE ${METAMPC_KIT_DIR}/toolchain-aarch64.cmake)
endif()
project(MetaModulePluginSDK LANGUAGES C CXX ASM)

if (NOT CMAKE_BUILD_TYPE)
	set(CMAKE_BUILD_TYPE Release)
endif()
set(CMAKE_EXPORT_COMPILE_COMMANDS ON)

file(READ ${METAMPC_KIT_DIR}/kit.json METAMPC_KIT_JSON)
string(JSON METAMPC_PACK_ABI GET "${METAMPC_KIT_JSON}" pack_abi)
string(JSON METAMPC_MM_COMMIT GET "${METAMPC_KIT_JSON}" metamodule_commit)

# Code generation for every target, as 4ms's arch_mp15x_a7 does for the MetaModule (same name, so brand CMake files
# that refer to it still work). As 4ms: -O3, -fno-math-errno, no -ffast-math. Unlike 4ms: thread-safe statics stay on
# (metaMPC creates modules on worker threads), and no warnings (brands are written for GCC; errors still stop).
add_library(arch_mp15x_a7 INTERFACE)
target_compile_options(arch_mp15x_a7 INTERFACE
	-O3 -fno-math-errno -fPIC -fno-common -ffunction-sections -fdata-sections -w
)
link_libraries(arch_mp15x_a7)

set(METAMPC_SDK ${METAMPC_KIT_DIR}/metamodule-plugin-sdk)
add_subdirectory(${METAMPC_SDK}/rack-interface ${CMAKE_CURRENT_BINARY_DIR}/plugin-sdk/rack-interface)
add_subdirectory(${METAMPC_SDK}/core-interface ${CMAKE_CURRENT_BINARY_DIR}/plugin-sdk/core-interface)
add_subdirectory(${METAMPC_SDK}/cpputil ${CMAKE_CURRENT_BINARY_DIR}/plugin-sdk/cpputil)
# The MetaModule's own C library is not used: Zig provides glibc and libc++. Empty target, for brands that name it.
add_library(metamodule-plugin-libc INTERFACE)
add_library(metamodule::plugin-libc ALIAS metamodule-plugin-libc)
add_library(metamodule-sdk INTERFACE)
target_link_libraries(metamodule-sdk INTERFACE metamodule::rack-interface metamodule::core-interface cpputil)

function(create_plugin)
	set(oneValueArgs SOURCE_LIB SOURCE_ASSETS DESTINATION PLUGIN_NAME PLUGIN_JSON)
	cmake_parse_arguments(P "" "${oneValueArgs}" "" ${ARGN})
	set(LIB ${P_SOURCE_LIB})

	# Brand slug: "MetaModuleBrandSlug" in plugin-mm.json if present, else "slug" in plugin.json (as 4ms's SDK)
	cmake_path(ABSOLUTE_PATH P_PLUGIN_JSON BASE_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR} NORMALIZE OUTPUT_VARIABLE PJ)
	if (NOT EXISTS ${PJ})
		message(FATAL_ERROR "metaMPC kit: plugin.json not found: ${PJ}")
	endif()
	file(READ ${PJ} PJC)
	string(JSON SLUG ERROR_VARIABLE err GET "${PJC}" slug)
	if (err)
		set(SLUG "")
	endif()
	set(PMJ ${CMAKE_CURRENT_SOURCE_DIR}/plugin-mm.json)
	if (EXISTS ${PMJ})
		file(READ ${PMJ} PMJC)
		string(JSON MMSLUG ERROR_VARIABLE err GET "${PMJC}" MetaModuleBrandSlug)
		if (NOT err AND NOT MMSLUG STREQUAL "")
			set(SLUG ${MMSLUG})
		endif()
	else()
		set(PMJ "")
	endif()
	if (SLUG STREQUAL "")
		message(FATAL_ERROR "metaMPC kit: no brand slug (plugin.json \"slug\" or plugin-mm.json \"MetaModuleBrandSlug\")")
	endif()
	message(STATUS "metaMPC kit: building pack ${SLUG}")
	set(METAMPC_PACK_SLUG ${SLUG} PARENT_SCOPE)

	# The brand's code may be in libraries linked into the plugin library, too
	set(SRC_TARGETS ${LIB})
	set(DEP_OBJS "")
	get_target_property(LINKED ${LIB} LINK_LIBRARIES)
	foreach(L IN LISTS LINKED)
		if (TARGET ${L} AND NOT L MATCHES "^(arch_mp15x_a7|metamodule-sdk|metamodule::.*|metamodule-plugin-libc|cpputil|cpputil::cpputil)$")
			get_target_property(T ${L} TYPE)
			get_target_property(IMP ${L} IMPORTED)
			if (NOT IMP AND (T STREQUAL "STATIC_LIBRARY" OR T STREQUAL "OBJECT_LIBRARY"))
				list(APPEND SRC_TARGETS ${L})
				list(APPEND DEP_OBJS $<TARGET_OBJECTS:${L}>)
			endif()
		endif()
	endforeach()
	foreach(T IN LISTS SRC_TARGETS)
		target_compile_definitions(${T} PRIVATE "METAMODULE_PLUGIN_BRAND_SLUG=\"${SLUG}\"")
	endforeach()

	target_link_libraries(${LIB} PRIVATE metamodule-sdk)
	target_compile_definitions(${LIB} PRIVATE METAMODULE)
	target_compile_options(${LIB} PRIVATE -fvisibility=hidden $<$<COMPILE_LANGUAGE:CXX>:-fvisibility-inlines-hidden>)

	if (DEFINED METAMPC_PACK_OUT)
		set(OUT ${METAMPC_PACK_OUT})
	else()
		cmake_path(ABSOLUTE_PATH P_DESTINATION BASE_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR} NORMALIZE OUTPUT_VARIABLE OUT)
	endif()

	# init() is the entry point, extern "C" or C++ (the MetaModule loader takes either)
	set(MAP ${CMAKE_CURRENT_BINARY_DIR}/${SLUG}-exports.map)
	file(WRITE ${MAP} "{\n  global:\n    init;\n    _Z4initPN4rack6plugin6PluginE;\n  local: *;\n};\n")
	set(SO ${CMAKE_CURRENT_BINARY_DIR}/${SLUG}.so)
	add_custom_command(
		OUTPUT ${SO}
		DEPENDS ${LIB} ${SRC_TARGETS} cpputil ${METAMPC_KIT_DIR}/lib/metampc.so
		COMMAND ${CMAKE_CXX_COMPILER} -shared -fPIC
			-Wl,--version-script=${MAP} -Wl,--undefined-version
			-Wl,--gc-sections -Wl,-Bsymbolic -Wl,--no-undefined -Wl,-s -Wl,-soname,${SLUG}.so
			-o ${SO}
			$<TARGET_OBJECTS:${LIB}> ${DEP_OBJS} $<TARGET_OBJECTS:cpputil>
			${METAMPC_KIT_DIR}/lib/metampc.so -lm -lpthread -ldl
		COMMAND_EXPAND_LISTS VERBATIM USES_TERMINAL
		COMMENT "metaMPC kit: linking ${SLUG}.so")

	set(STAMP ${CMAKE_CURRENT_BINARY_DIR}/${SLUG}-pack.stamp)
	add_custom_command(
		OUTPUT ${STAMP}
		DEPENDS ${SO} ${PJ}
		COMMAND ${CMAKE_COMMAND}
			-DSLUG=${SLUG} -DSO=${SO} -DOUT=${OUT} -DPLUGIN_JSON=${PJ} -DPLUGIN_MM_JSON=${PMJ}
			-DASSETS=${P_SOURCE_ASSETS} -DPACK_ABI=${METAMPC_PACK_ABI} -DMM_COMMIT=${METAMPC_MM_COMMIT}
			"-DPACK_VERSION=${PACK_VERSION}" "-DPACK_SOURCE_REPO=${PACK_SOURCE_REPO}"
			"-DPACK_SOURCE_COMMIT=${PACK_SOURCE_COMMIT}" "-DPACK_LICENSES=${PACK_LICENSES}"
			-P ${METAMPC_KIT_DIR}/make_pack.cmake
		COMMAND ${CMAKE_COMMAND} -E touch ${STAMP}
		VERBATIM USES_TERMINAL
		COMMENT "metaMPC kit: writing pack ${OUT}/${SLUG}")
	add_custom_target(plugin ALL DEPENDS ${STAMP})
endfunction()

cmake_minimum_required(VERSION 3.20)
project(kernel_native_host_example LANGUAGES C CXX)

add_library(kernel_c_sdk STATIC ../../sdk/c/kernel_client.c)
target_include_directories(kernel_c_sdk PUBLIC ../../sdk/c)
target_compile_features(kernel_c_sdk PUBLIC c_std_11)

add_executable(native_host main.cpp)
target_link_libraries(native_host PRIVATE kernel_c_sdk)
target_include_directories(native_host PRIVATE ../../sdk/c ../../sdk/cpp)
target_compile_features(native_host PRIVATE cxx_std_17)

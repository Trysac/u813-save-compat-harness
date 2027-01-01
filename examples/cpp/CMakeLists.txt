# Example adapter: links the save library u726 at a fixed commit. The harness itself never builds this folder.
cmake_minimum_required(VERSION 3.29)
project(savecompat_cpp_example LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

include(FetchContent)
FetchContent_Declare(
  save_game_serializer
  GIT_REPOSITORY https://github.com/Trysac/u726-save-game-serializer.git
  GIT_TAG 2b0eec35f113e4f90c79f136541ba735de78294c)
FetchContent_MakeAvailable(save_game_serializer)

add_executable(make_save make_save.cpp)
add_executable(adapter adapter.cpp)
# The same loader with a defect on purpose: it forgets the unlocks. The harness must report it.
add_executable(adapter_broken adapter.cpp)
target_compile_definitions(adapter_broken PRIVATE EXAMPLE_LOSES_UNLOCKS)

foreach(target make_save adapter adapter_broken)
  target_compile_options(${target} PRIVATE -Wall -Wextra -Wpedantic -Werror)
  target_link_libraries(${target} PRIVATE trysac::save_game_serializer)
  if(MINGW)
    target_link_options(${target} PRIVATE -static)
  endif()
endforeach()

// Writes a save in an old or the current format, to have something to store in the collection.
// A real project stores saves written by its released builds instead.
#include <iostream>
#include <string>

#include "game_save.hpp"
#include "trysac/save_game_serializer/file.hpp"

int main(int argc, char** argv) {
  if (argc < 5) {
    std::cerr << "usage: make_save <format 1-3> <level> <coins> <path> [unlock...]\n";
    return 64;
  }
  const int format = std::stoi(argv[1]);
  if (format < 1 || format > static_cast<int>(example::kCurrentFormat)) {
    std::cerr << "unknown format\n";
    return 64;
  }
  example::Progress progress{std::stoi(argv[2]), std::stoi(argv[3]), {}};
  for (int i = 5; i < argc; ++i) {
    progress.unlocks.emplace_back(argv[i]);
  }
  namespace sgs = trysac::save_game_serializer;
  sgs::save_file(argv[4], sgs::save(example::kFields, progress, static_cast<std::uint32_t>(format)));
  return 0;
}

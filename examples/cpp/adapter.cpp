// savecompat adapter: loads the save given as the last argument with the game's own loader and prints its progress.
// Exit codes: 0 progress printed, 10 the loader refused the save, 64 wrong usage.
#include <cstdio>
#include <iostream>
#include <string>

#include "game_save.hpp"
#include "trysac/save_game_serializer/errors.hpp"
#include "trysac/save_game_serializer/file.hpp"

namespace {

std::string json_string(const std::string& text) {
  std::string out = "\"";
  for (const char c : text) {
    if (c == '"' || c == '\\') {
      out += '\\';
      out += c;
    } else if (static_cast<unsigned char>(c) < 0x20) {
      char escaped[7];
      std::snprintf(escaped, sizeof escaped, "\\u%04x", static_cast<unsigned>(c));
      out += escaped;
    } else {
      out += c;
    }
  }
  return out + "\"";
}

}  // namespace

int main(int argc, char** argv) {
  if (argc < 2) {
    std::cerr << "usage: adapter <save>\n";
    return 64;
  }
  namespace sgs = trysac::save_game_serializer;
  example::Progress progress;
  bool recovered = false;
  try {
    const sgs::LoadResult file = sgs::load_file(argv[argc - 1]);
    recovered = file.recovered;
    sgs::load(example::kFields, progress, file.data, example::kCurrentFormat, example::migrations());
  } catch (const sgs::SaveError& error) {
    std::cerr << "refused: " << error.what() << '\n';
    return 10;
  }
#ifdef EXAMPLE_LOSES_UNLOCKS
  progress.unlocks.clear();
#endif
  std::cout << "{\"level\":" << progress.level << ",\"coins\":" << progress.coins << ",\"unlocks\":[";
  for (std::size_t i = 0; i < progress.unlocks.size(); ++i) {
    std::cout << (i == 0 ? "" : ",") << json_string(progress.unlocks[i]);
  }
  std::cout << ']' << (recovered ? ",\"recovered_from_backup\":true" : "") << "}\n";
  return 0;
}

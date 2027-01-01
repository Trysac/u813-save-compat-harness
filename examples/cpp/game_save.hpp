// The save format of the example game: what your own game already has.
#pragma once

#include <cstdint>
#include <string>
#include <vector>

#include "trysac/save_game_serializer/archive.hpp"
#include "trysac/save_game_serializer/migrations.hpp"

namespace example {

namespace sgs = trysac::save_game_serializer;

// Format 1: level counts from 0, coins are whole coins.
// Format 2: coins are stored in hundredths.
// Format 3: level counts from 1.
constexpr std::uint32_t kCurrentFormat = 3;

struct Progress {
  int level = 0;
  int coins = 0;
  std::vector<std::string> unlocks;
};

inline const auto kFields = [](auto& archive, Progress& progress) {
  archive.field(1, progress.level);
  archive.field(2, progress.coins);
  archive.field(3, progress.unlocks);
};

inline sgs::Migrations migrations() {
  return sgs::Migrations()
      .add(1, 2,
           [](sgs::FieldMap& fields) {
             sgs::write_field(fields, 2, sgs::read_field<int>(fields, 2).value_or(0) * 100);
           })
      .add(2, 3, [](sgs::FieldMap& fields) {
        sgs::write_field(fields, 1, sgs::read_field<int>(fields, 1).value_or(0) + 1);
      });
}

}  // namespace example

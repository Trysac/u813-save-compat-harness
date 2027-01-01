# C++ adapter for u726

Status: **not tested.** The harness does not depend on u726; this adapter only prints the JSON.

The adapter is a small executable that loads a save with your C++ save library (for example the
maintainer's u726) and prints the progress fields. Replace `load_progress` with the real call of the
library; its name here is a placeholder, not the library API.

```cpp
#include <cstdio>
#include <string>
#include <vector>

struct Progress {
    int level;
    int coins;
    std::vector<std::string> unlocks;
};

// Placeholder: call the save library here and return false on a controlled refusal.
bool load_progress(const char* path, Progress& out);

int main(int argc, char** argv) {
    if (argc != 2) return 64;
    Progress p;
    if (!load_progress(argv[1], p)) return 10;
    std::printf("{\"level\":%d,\"coins\":%d,\"unlocks\":[", p.level, p.coins);
    for (size_t i = 0; i < p.unlocks.size(); ++i) {
        std::printf("%s\"%s\"", i ? "," : "", p.unlocks[i].c_str());
    }
    std::printf("]}\n");
    return 0;
}
```

Run it with `savecompat run --root <collection> --config limits.json -- ./adapter`.

# Examples

Two adapters for the same small game, in three save formats. Format 1 counted levels from 0 and coins in hundreds, format 2 counted levels from 0, and format 3 is current. `limits.json` declares those conversions, and `v1.summary.json` to `v3.summary.json` hold the progress expected from each save.

Both were run on 2027-01-01 on Windows 11 with the three saves. `run` and `mutate` passed, the loader that loses unlocks failed with `field-decreased`, and removing the conversions failed with `conversion-missing` for formats 1 and 2.

## C++ with u726

```
cmake -S examples/cpp -B build -G Ninja
cmake --build build
```

CMake downloads u726 at a fixed commit. The build gives three programs:

- `make_save` writes a save in the chosen format.
- `adapter` loads a save and prints its progress.
- `adapter_broken` loses the unlocks, to see the harness fail.

```
savecompat run --root saves --config examples/limits.json -- build/adapter
```

## Unity

Tested with Unity 6000.3.27f1, Windows player, Mono. Copy `unity/SaveCompat` into `Assets/` and build:

```
Unity.exe -batchmode -nographics -quit -projectPath <project> -executeMethod SaveCompatExample.Editor.SaveCompatExampleBuild.Build -logFile build.log
savecompat run --root saves --config examples/limits.json -- <project>/Builds/SaveCompat/Player/game.exe -batchmode -nographics -logFile - -saveCompat
```

- `-logFile -` is required. With a file name, Unity sends standard output to that file and the harness reports `game-crash`.
- `-saveCompat` must be the last argument, because the harness adds the save path after it.
- Add `-loseUnlocks` before `-saveCompat` to see the harness fail.
- Unity prints its own lines, so the adapter marks its progress line with `savecompat:`.

To use either one in a game, replace the sample loader with the game's own and keep the output and exit codes: 0 with progress, 10 for a controlled refusal.

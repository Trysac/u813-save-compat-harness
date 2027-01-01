# Unity (C#) adapter

Status: **not tested until run in the test project.** It is a sketch of the contract.

The harness calls a command with the save path and reads JSON from standard output. With Unity, build a
small console or batch-mode executable that references your game's save code, calls the real loader and
prints the progress. Exit code 10 means a controlled refusal.

```csharp
using System;
using UnityEngine;

[Serializable]
public class ProgressDto
{
    public int level;
    public int coins;
    public string[] unlocks;
}

public static class SaveCompatAdapter
{
    // Usage: <built executable> <save path>
    public static int Main(string[] args)
    {
        if (args.Length != 1) return 64;
        try
        {
            // Replace with your own loader. It must work on the path it receives.
            var save = MyGame.SaveSystem.Load(args[0]);
            var dto = new ProgressDto { level = save.Level, coins = save.Coins, unlocks = save.Unlocks };
            Console.WriteLine(JsonUtility.ToJson(dto));
            return 0;
        }
        catch (MyGame.SaveRefusedException)
        {
            return 10;
        }
    }
}
```

Run it with `savecompat run --root <collection> --config limits.json -- <executable>`.

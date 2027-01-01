// savecompat adapter: when the player starts with -saveCompat, it loads the save given as the last argument with the
// game's own loader, prints its progress on standard output and quits before the first scene loads.
using System;
using System.IO;
using System.Text;
using UnityEngine;

namespace SaveCompatExample
{
    public static class SaveCompatAdapter
    {
        private const int ExitOk = 0;
        private const int ExitRefused = 10;
        private const int ExitFailed = 1;

        [Serializable]
        private sealed class Progress
        {
            public int level;
            public int coins;
            public string[] unlocks;
            public bool recovered_from_backup;
        }

        [RuntimeInitializeOnLoadMethod(RuntimeInitializeLoadType.BeforeSceneLoad)]
        private static void OnPlayerStart()
        {
            string[] args = Environment.GetCommandLineArgs();
            if (Application.isEditor || Array.IndexOf(args, "-saveCompat") < 0)
            {
                return;
            }

            Application.Quit(Run(args[args.Length - 1], Array.IndexOf(args, "-loseUnlocks") >= 0));
        }

        private static int Run(string path, bool loseUnlocks)
        {
            try
            {
                GameSave save = GameSave.Load(path, out bool recovered);
                var progress = new Progress
                {
                    level = save.level,
                    coins = save.coins,
                    // A defect on purpose, to see the harness report it.
                    unlocks = loseUnlocks ? new string[0] : save.unlocks,
                    recovered_from_backup = recovered,
                };

                // The player prints its own lines on the same stream, so the harness needs the marked line.
                // Console.Out is not connected in a player; the process's own standard output is.
                using (Stream stdout = Console.OpenStandardOutput())
                {
                    byte[] bytes = new UTF8Encoding(false).GetBytes("\nsavecompat:" + JsonUtility.ToJson(progress) + "\n");
                    stdout.Write(bytes, 0, bytes.Length);
                    stdout.Flush();
                }

                return ExitOk;
            }
            catch (SaveRefusedException error)
            {
                Debug.LogWarning("save refused: " + error.Message);
                return ExitRefused;
            }
            catch (Exception error)
            {
                Debug.LogException(error);
                return ExitFailed;
            }
        }
    }
}

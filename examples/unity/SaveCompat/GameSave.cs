// The save format of the example game: what your own game already has.
using System;
using System.IO;
using UnityEngine;

namespace SaveCompatExample
{
    /// <summary>Raised when the loader refuses a save on purpose.</summary>
    public sealed class SaveRefusedException : Exception
    {
        public SaveRefusedException(string message)
            : base(message)
        {
        }
    }

    /// <summary>
    /// Progress of the example game. Format 1: level counts from 0 and coins are whole coins. Format 2: coins are
    /// stored in hundredths. Format 3: level counts from 1.
    /// </summary>
    [Serializable]
    public sealed class GameSave
    {
        public const int CurrentFormat = 3;

        public int format;
        public int level;
        public int coins;
        public string[] unlocks;

        public static void Write(string path, GameSave save)
        {
            File.WriteAllText(path, JsonUtility.ToJson(save));
        }

        /// <summary>Loads a save of any known format; falls back to "path.bak" when the main file is damaged.</summary>
        public static GameSave Load(string path, out bool recovered)
        {
            recovered = false;
            try
            {
                return Parse(File.ReadAllText(path));
            }
            catch (Exception error) when (error is SaveRefusedException || error is IOException)
            {
                string backup = path + ".bak";
                if (!File.Exists(backup))
                {
                    throw new SaveRefusedException(error.Message);
                }

                GameSave save = Parse(File.ReadAllText(backup));
                recovered = true;
                return save;
            }
        }

        private static GameSave Parse(string text)
        {
            GameSave save;
            try
            {
                save = JsonUtility.FromJson<GameSave>(text);
            }
            catch (ArgumentException)
            {
                throw new SaveRefusedException("the save is not valid JSON");
            }

            if (save == null || save.format < 1 || save.unlocks == null)
            {
                throw new SaveRefusedException("the save is damaged");
            }

            if (save.format > CurrentFormat)
            {
                throw new SaveRefusedException("the save was written by a newer build");
            }

            if (save.format == 1)
            {
                save.coins *= 100;
                save.format = 2;
            }

            if (save.format == 2)
            {
                save.level += 1;
                save.format = 3;
            }

            return save;
        }
    }
}

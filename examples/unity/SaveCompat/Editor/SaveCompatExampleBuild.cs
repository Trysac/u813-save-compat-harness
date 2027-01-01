// Writes three example saves and builds the player used by the adapter.
// Unity -batchmode -quit -projectPath <project> -executeMethod SaveCompatExample.Editor.SaveCompatExampleBuild.Build
using System;
using System.IO;
using UnityEditor;
using UnityEditor.Build.Reporting;
using UnityEditor.SceneManagement;

namespace SaveCompatExample.Editor
{
    public static class SaveCompatExampleBuild
    {
        private const string Output = "Builds/SaveCompat";

        public static void Build()
        {
            Directory.CreateDirectory(Output);
            string[] unlocks = { "double-jump", "map" };
            Write(1, 4, 120, unlocks);
            Write(2, 4, 12000, unlocks);
            Write(3, 5, 12000, unlocks);

            const string scene = "Assets/SaveCompatExample.unity";
            EditorSceneManager.SaveScene(EditorSceneManager.NewScene(NewSceneSetup.EmptyScene), scene);
            BuildReport report = BuildPipeline.BuildPlayer(
                new[] { scene }, Output + "/Player/game.exe", BuildTarget.StandaloneWindows64, BuildOptions.None);
            if (report.summary.result != BuildResult.Succeeded)
            {
                throw new InvalidOperationException("the player build failed: " + report.summary.result);
            }
        }

        private static void Write(int format, int level, int coins, string[] unlocks)
        {
            var save = new GameSave { format = format, level = level, coins = coins, unlocks = unlocks };
            GameSave.Write(Output + "/v" + format + ".sav", save);
        }
    }
}

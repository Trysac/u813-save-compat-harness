# Engine evidence, 2027-01-01

- Level: **L2**
- Engine: Unity 6000.3.27f1 and a C++ program
- System: Windows 11
- Tool commit: `bedfe726`, or the last commit before it for the cases run earlier that day

The level holds only for this engine and version.

| Case | Expected | Observed |
|---|---|---|
| Three save versions of a sample game, with declared conversions | pass | pass in Unity and in C++ |
| Format change without a conversion | fail | reported |
| Loader that loses a field without saying so | fail | reported |

## Limits

- The raw reports were not kept, so this folder holds the results only.
- This run found three defects that the synthetic tests had missed. They were corrected before the final run.
- The sample game is generated. No shipped game's saves were used, and Unreal was not tried.

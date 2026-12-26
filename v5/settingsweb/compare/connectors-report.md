Screen compare: 9 pairs in 2 views (1440x900-light, 1440x900-dark), 21 differences outside the limits.

| Pair | Property | Design | Screen | Difference | Views |
| --- | --- | --- | --- | --- | --- |
| menu back | fontSize | 15 | 14 | -1 | all |
| menu back | fontWeight | 600 | 400 | -200 | all |
| menu back | borderRadius | 0 | 5 | +5 | all |
| group label: mine | y | 146 | 150 | +4 | all |
| group label: mine | height | 25.4 | 27.9 | +2.5 | all |
| group label: mine | fontSize | 12 | 13 | +1 | all |
| menu row | y | 171.4 | 177.9 | +6.5 | all |
| menu row: current | y | 597.8 | 485.8 | -112 | all |
| menu row: current | gap (vertical) | 392.4 (scale: 392) | 273.9 | -118.1 | all |
| group label: organization | height | 41.4 | 27.9 | -13.5 | all |
| group label: organization | fontSize | 12 | 13 | +1 | all |
| group label: organization | padding | 18 12 6 12 (scale: 16 or 20, 12, 6, 12) | 4 12 6 12 | -12 0 0 0 | all |
| screen title | height | 35.1 | 31.2 | -3.9 | all |
| screen title | lineHeight | 35.1 | 31.2 | -3.9 | all |
| clusters heading | gap (vertical) | 327.2 (scale: 328) | 193.4 | -134.6 | all |
| register cluster button | x | 1196 | 1188 | -8 | all |
| register cluster button | fontSize | 15 | 14 | -1 | all |
| register cluster button | borderColor | #dadada | #e3e5e7 | differs | 1440x900-light |
| register cluster button | padding | 8 15 8 15 (scale: 8, 16, 8, 16) | 0 15 0 15 | -8 -1 -8 -1 | all |
| register cluster button | gap (horizontal) | 697 (scale: 696) | 675 | -21 | all |
| menu find | borderColor | #242425 | #1f1f20 | differs | 1440x900-dark |

Different on purpose:

| Pair | Property | Design | Screen | Difference | Why | Views |
| --- | --- | --- | --- | --- | --- | --- |
| group label: organization | y | 346.4 | 287.9 | -58.5 | the web draws no AI accounts, personal connectors or skills row, which it has nothing behind | all |
| clusters heading | y | 406.8 | 271 | -135.7 | one service is seeded where the design draws three | all |
| register cluster button | y | 397.8 | 262 | -135.7 | one service is seeded where the design draws three | all |

Text differs, so the width is not judged:

| Pair | Property | Design | Screen | Difference | Views |
| --- | --- | --- | --- | --- | --- |
| clusters heading | width | 69 "봇 클러스터" | 83 "봇 클러스터1" | text differs | all |
| register cluster button | width | 114 "클러스터 등록" | 122 "봇 클러스터 등록" | text differs | all |

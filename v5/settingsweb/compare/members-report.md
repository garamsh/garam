Screen compare: 10 pairs in 2 views (1440x900-light, 1440x900-dark), 16 differences outside the limits.

| Pair | Property | Design | Screen | Difference | Views |
| --- | --- | --- | --- | --- | --- |
| menu back | fontSize | 15 | 14 | -1 | all |
| menu back | fontWeight | 600 | 400 | -200 | all |
| menu back | borderRadius | 0 | 5 | +5 | all |
| group label: mine | y | 146 | 150 | +4 | all |
| group label: mine | height | 25.4 | 27.9 | +2.5 | all |
| group label: mine | fontSize | 12 | 13 | +1 | all |
| menu row | y | 171.4 | 177.9 | +6.5 | all |
| menu row: current | y | 457.8 | 383.8 | -74 | all |
| menu row: current | gap (vertical) | 252.4 (scale: 252) | 171.9 | -80.1 | all |
| group label: organization | height | 41.4 | 27.9 | -13.5 | all |
| group label: organization | fontSize | 12 | 13 | +1 | all |
| group label: organization | padding | 18 12 6 12 (scale: 16 or 20, 12, 6, 12) | 4 12 6 12 | -12 0 0 0 | all |
| screen title | height | 35.1 | 31.2 | -3.9 | all |
| screen title | lineHeight | 35.1 | 31.2 | -3.9 | all |
| member name | y | 170.4 | 181 | +10.6 | all |
| menu find | borderColor | #242425 | #1f1f20 | differs | 1440x900-dark |

Different on purpose:

| Pair | Property | Design | Screen | Difference | Why | Views |
| --- | --- | --- | --- | --- | --- | --- |
| group label: organization | y | 346.4 | 287.9 | -58.5 | the web draws no AI accounts, personal connectors or skills row, which it has nothing behind | all |

Text differs, so the width is not judged:

| Pair | Property | Design | Screen | Difference | Views |
| --- | --- | --- | --- | --- | --- |
| screen title | width | 87 "구성원 5" | 64.1 "구성원" | text differs | all |
| member name | width | 708 "샘" | 36 "김도현" | text differs | all |

Screen compare: 15 pairs in 2 views (1440x900-light, 1440x900-dark), 22 differences outside the limits.

| Pair | Property | Design | Screen | Difference | Views |
| --- | --- | --- | --- | --- | --- |
| menu back | fontSize | 15 | 14 | -1 | all |
| menu back | fontWeight | 600 | 400 | -200 | all |
| menu back | borderRadius | 0 | 5 | +5 | all |
| group label: mine | y | 146 | 150 | +4 | all |
| group label: mine | height | 25.4 | 27.9 | +2.5 | all |
| group label: mine | fontSize | 12 | 13 | +1 | all |
| menu row | y | 171.4 | 177.9 | +6.5 | all |
| menu row: current | y | 387.8 | 315.8 | -72 | all |
| menu row: current | gap (vertical) | 182.4 (scale: 184) | 103.9 | -80.1 | all |
| group label: organization | height | 41.4 | 27.9 | -13.5 | all |
| group label: organization | fontSize | 12 | 13 | +1 | all |
| group label: organization | padding | 18 12 6 12 (scale: 16 or 20, 12, 6, 12) | 4 12 6 12 | -12 0 0 0 | all |
| screen title | height | 35.1 | 31.2 | -3.9 | all |
| screen title | lineHeight | 35.1 | 31.2 | -3.9 | all |
| section title | gap (vertical) | 43.6 (scale: 44) | 46.4 | +2.4 | all |
| rename button | borderColor | #dadada | #e3e5e7 | differs | 1440x900-light |
| rename button | padding | 8 15 8 15 (scale: 8, 16, 8, 16) | 0 15 0 15 | -8 -1 -8 -1 | all |
| delete button | color | #17181b | #b7191c | differs | 1440x900-light |
| delete button | borderColor | #dadada | #e3e5e7 | differs | 1440x900-light |
| delete button | padding | 8 15 8 15 (scale: 8, 16, 8, 16) | 0 15 0 15 | -8 -1 -8 -1 | all |
| menu find | borderColor | #242425 | #1f1f20 | differs | 1440x900-dark |
| delete button | color | #edeef0 | #ff7e76 | differs | 1440x900-dark |

Different on purpose:

| Pair | Property | Design | Screen | Difference | Why | Views |
| --- | --- | --- | --- | --- | --- | --- |
| group label: organization | y | 346.4 | 287.9 | -58.5 | the web draws no AI accounts, personal connectors or skills row, which it has nothing behind | all |

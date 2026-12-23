# Череп и костяная крыса · №38А и №38Б

## Череп у стены

Постановка в TestSwarmFrames, 960×540. Первая детонация на тике 43, следующая на 52. Герой стоит в пределах ядра первого взрыва. Одинаковые ракурс и тики до и после. Кадры лежат локально в игнорируемом Git каталоге screenshots.

| Фаза | 3D до | 3D после | Voxel до | Voxel после |
|---|---|---|---|---|
| Полёт | [кадр](screenshots/swarm38/before/3d-skull-006.png) | [кадр](screenshots/swarm38/after/3d-skull-006.png) | [кадр](screenshots/swarm38/before/voxel-skull-006.png) | [кадр](screenshots/swarm38/after/voxel-skull-006.png) |
| Наведение | [кадр](screenshots/swarm38/before/3d-skull-020.png) | [кадр](screenshots/swarm38/after/3d-skull-020.png) | [кадр](screenshots/swarm38/before/voxel-skull-020.png) | [кадр](screenshots/swarm38/after/voxel-skull-020.png) |
| Фиксация | [кадр](screenshots/swarm38/before/3d-skull-025.png) | [кадр](screenshots/swarm38/after/3d-skull-025.png) | [кадр](screenshots/swarm38/before/voxel-skull-025.png) | [кадр](screenshots/swarm38/after/voxel-skull-025.png) |
| Пикирование | [кадр](screenshots/swarm38/before/3d-skull-039.png) | [кадр](screenshots/swarm38/after/3d-skull-039.png) | [кадр](screenshots/swarm38/before/voxel-skull-039.png) | [кадр](screenshots/swarm38/after/voxel-skull-039.png) |
| Тик урона | [кадр](screenshots/swarm38/before/3d-skull-043.png) | [кадр](screenshots/swarm38/after/3d-skull-043.png) | [кадр](screenshots/swarm38/before/voxel-skull-043.png) | [кадр](screenshots/swarm38/after/voxel-skull-043.png) |
| Осколки и волна | [кадр](screenshots/swarm38/before/3d-skull-046.png) | [кадр](screenshots/swarm38/after/3d-skull-046.png) | [кадр](screenshots/swarm38/before/voxel-skull-046.png) | [кадр](screenshots/swarm38/after/voxel-skull-046.png) |
| Две зоны | [кадр](screenshots/swarm38/before/3d-pack-046.png) | [кадр](screenshots/swarm38/after/3d-pack-046.png) | [кадр](screenshots/swarm38/before/voxel-pack-046.png) | [кадр](screenshots/swarm38/after/voxel-pack-046.png) |
| Второй взрыв | [кадр](screenshots/swarm38/before/3d-pack-052.png) | [кадр](screenshots/swarm38/after/3d-pack-052.png) | [кадр](screenshots/swarm38/before/voxel-pack-052.png) | [кадр](screenshots/swarm38/after/voxel-pack-052.png) |

По кадрам видно, что золотая сфера раньше закрывала весь череп при фиксации. Сейчас видны челюсть, огонь и трещины. Внешний край предупреждения проходит по радиусу 2,6 м. Цвет меняется с золотого на красно-оранжевый при фиксации. Голубая волна появляется по факту взрыва. Она достигает края за 8 тиков и гаснет к 14-му. Урон однократный на ImpactTick. Вблизи стены часть круга скрыта геометрией. Линию видимости для урона проверяет сервер.

## Уход по прямой

TestRatPursuit, 180 тиков при 30 Гц, Страж бежит со скоростью 5,2 м/с. Первое решение и дистанции между центрами измерены в конце соответствующего тика. В колонке «конец» указана дистанция при завершении первой атаки, включая промах. Все успешные первые контакты до и после произошли на 0,830 м.

| Старт, м | До, атака и тик | Выбор → конец, м | После, атака и тик | Выбор → конец, м | Первое попадание до → после, с | Попадания за 6 с до → после |
|---|---|---|---|---|---|---|
| 0,83 | bite 1 | 1,003 → 1,870 | spring 3 | 1,003 → 0,830 | 1,63 → 0,47 | 2 → 5 |
| 0,90 | bite 1 | 1,073 → 1,940 | spring 3 | 1,003 → 0,830 | 1,63 → 0,47 | 2 → 5 |
| 1,00 | bite 3 | 1,093 → 1,960 | spring 3 | 1,093 → 0,830 | 1,70 → 0,47 | 2 → 5 |
| 1,10 | bite 6 | 1,073 → 1,940 | spring 3 | 1,193 → 0,830 | 1,80 → 0,47 | 2 → 5 |
| 1,30 | bite 11 | 1,073 → 1,940 | spring 3 | 1,393 → 0,830 | 1,97 → 0,47 | 2 → 5 |
| 1,50 | bite 16 | 1,073 → 1,940 | spring 3 | 1,593 → 0,830 | 2,13 → 0,47 | 2 → 5 |
| 1,60 | spring 3 | 1,693 → 0,830 | spring 3 | 1,693 → 0,830 | 0,53 → 0,53 | 2 → 5 |
| 2,10 | spring 3 | 2,193 → 0,830 | spring 3 | 2,193 → 0,830 | 0,53 → 0,53 | 2 → 5 |
| 3,00 | spring 6 | 2,973 → 0,830 | spring 6 | 2,973 → 0,830 | 0,63 → 0,63 | 2 → 4 |
| 6,00 | spring 81 | 2,973 → 0,830 | spring 81 | 2,973 → 0,830 | 3,13 → 3,13 | 2 → 3 |

Бросок вблизи требует трёх последовательных тиков отхода. Направление фиксируется при выборе, упреждение ограничено скоростью обычного бега на 11 тиков. Подготовка занимает 7 тиков, движение до 4 тиков. Смена направления на перпендикулярное через 3 тика после выбора и рывок вбок позволяют уйти. Укус по стоящей цели с 1 м по-прежнему попадает на тике 6. Повторные попадания участились из-за устранения промахов вблизи. На живом плейтесте оценить частоту укусов в группе и время для реакции.

## Повтор проверки

В PowerShell из корня проекта, с доступом к OpenGL для съёмки. Для сохранения исходного сравнения задайте новый каталог.

```powershell
$env:CGO_ENABLED = "0"
$env:PATH = "$PWD\bin;$env:PATH"
go test -count=1 -v ./internal/simulation -run '^TestRat(Pursuit|ShortSpring)$'
go test -count=1 ./internal/render/... -run 'Skull|Swarm|ShortSpring|FlightSampling'
$env:DUNGEONFORGE_RENDER_TEST = "1"
$env:DUNGEONFORGE_SCREENSHOTS = "$PWD\screenshots\swarm38\repeat"
go test -count=1 ./internal/render -run '^TestSwarmFrames$'
```

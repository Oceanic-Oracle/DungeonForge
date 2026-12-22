# Интерфейс забега №37A

Проверка идёт от `cmd/client/main.go` через `Menu.Front`, `Renderer.Draw`, `Menu.Overlay` и обработчики окон в `internal/render`. Кадры лежат локально в `screenshots/37a`. Git игнорирует этот каталог. В таблицах показан один из вариантов каждого состояния. Версии для 1280×720, EN и voxel лежат рядом.

## До и после

Исходный вариант снят с рабочей копии после №37. В сравнении наград исходное окно нарисовано поверх HUD, итоговое — через штатный режим выбора со скрытым HUD. Кадры постановочные. Изменения состояния показаны отдельно от сравнения оформления.

| Экран | До | После |
|---|---|---|
| HUD | [До](screenshots/37a/before/hud-3d-ru-800.png) | [После](screenshots/37a/RunUIFrames/hud-3d-ru-800.png) |
| Карта | [До](screenshots/37a/before/map-3d-ru-800.png) | [После](screenshots/37a/RunUIFrames/map-3d-ru-800.png) |
| Фонтан | [До](screenshots/37a/before/reward-3d-ru-800.png) | [После](screenshots/37a/RunUIFrames/reward-3d-ru-800.png) |
| T | [До](screenshots/37a/before/training-3d-ru-800.png) | [После](screenshots/37a/RunUIFrames/training-3d-ru-800.png) |
| Победа | [До](screenshots/37a/before/victory-3d-ru-800.png) | [После](screenshots/37a/RunUIFrames/victory-3d-ru-800.png) |
| Поражение | [До](screenshots/37a/before/defeat-3d-ru-800.png) | [После](screenshots/37a/RunUIFrames/defeat-3d-ru-800.png) |

## Экраны и окна

В колонке реализации указаны файлы внутри `internal/render`. Сохранённые экраны №36 и №37 включены в повторную проверку.

| Состояние | Реализация и проверка | Кадр |
|---|---|---|
| Начало игры | menu, forge_menu · главное меню №36 | [1](screenshots/37a/InterfaceFrames/home-ru-800.png) |
| Список лобби | lobbies · вход в доступное лобби | [1](screenshots/37a/InterfaceFrames/list-ru-800.png) |
| Создание и ввод сида | seed · длинный сид | [1](screenshots/37a/InterfaceFrames/create-ru-800.png) |
| Выбор класса | menu, seed · занятый класс и копирование | [1](screenshots/37a/InterfaceFrames/class-ru-800.png) |
| Подготовка, ожидание мира и героя | menu · общий экран загрузки | [1](screenshots/37a/InterfaceFrames/loading-ru-800.png) |
| Разрыв связи | menu, main · отсчёт, повтор и возврат | [1](screenshots/37a/InterfaceFrames/retry-ru-800.png) |
| Ожидание запуска | lobbies, seed, hud · устранён дубль сида | [1](screenshots/37a/InterfaceFrames/scene-waiting-3d-ru-800.png) |
| Хост и гость | lobbies, seed · длинный сид, разные действия | [1](screenshots/37a/RunUIFrames/waiting1-3d-ru-800.png) · [2](screenshots/37a/RunUIFrames/waiting2-3d-ru-800.png) |
| Esc, выход и отмена | navigation · возврат в игру и подтверждение | [1](screenshots/37a/InterfaceFrames/esc-ru-800.png) · [2](screenshots/37a/RunUIFrames/leave-3d-ru-800.png) |
| Настройки в меню и в игре | menu, navigation · язык и рендер | [1](screenshots/37a/InterfaceFrames/settings-ru-800.png) · [2](screenshots/37a/InterfaceFrames/scene-settings-3d-ru-800.png) |
| I, герой и навыки | navigation, skill_menu · предупреждение о неактивной пассивке | [1](screenshots/37a/InterfaceFrames/hero-ru-800.png) |
| История наград и подсказка | skill_menu · страницы и наведение | [1](screenshots/37a/MenuFrames/history-800x540-ru-tooltip.png) |
| Реликвии, запас и обмен | relic · выбор с любой стороны, сравнение | [1](screenshots/37a/InterfaceFrames/relics-ru-800.png) · [2](screenshots/37a/RelicFrames/compare-800-ru-3d.png) · [3](screenshots/37a/RelicFrames/choose-reserve-800-ru-3d.png) |
| Улучшение и получение осколка | relic, chest · цена, результат, максимум | [1](screenshots/37a/RelicFrames/rank-up-800-ru-3d.png) · [2](screenshots/37a/RelicFrames/shard-800-ru-3d.png) · [3](screenshots/37a/RelicFrames/maxed-800-ru-3d.png) |
| Боевой HUD | hud, hotbar, icons · Страж, Следопыт, Клирик | [1](screenshots/37a/RunUIFrames/hud-3d-ru-800.png) · [2](screenshots/37a/RunUIFrames/ranger-3d-ru-800.png) · [3](screenshots/37a/RunUIFrames/cleric-3d-ru-800.png) |
| Пустые слоты и алтарь | hotbar · контур и подсказка | [1](screenshots/37a/RunUIFrames/empty-3d-ru-800.png) · [2](screenshots/37a/RunUIFrames/empty-hint-3d-ru-800.png) |
| Активные навыки | hotbar · Q до и после обмена с E | [1](screenshots/37a/RunUIFrames/q-3d-ru-800.png) · [2](screenshots/37a/RunUIFrames/swapped-q-3d-ru-800.png) |
| Пассивка I и III | hotbar · ранг, описание, зависимость от навыка | [1](screenshots/37a/RunUIFrames/passive-3d-ru-800.png) · [2](screenshots/37a/RunUIFrames/passive3-3d-ru-800.png) · [3](screenshots/37a/RunUIFrames/cleric-hint-3d-ru-800.png) |
| Эффекты, ресурс и таймеры | hud · временные HP, сеть, щит и нехватка маны | [1](screenshots/37a/RunUIFrames/effects-3d-ru-800.png) |
| Орда и Моргрейв | hud, king_camera · волны и ритуал | [1](screenshots/37a/TrainingHallFrames/10-horde-voxel-en-800.png) · [2](screenshots/37a/KingFrames/king-800-ritual-effects-3d.png) |
| Отладка | debug · диагностический слой | [1](screenshots/37a/RunUIFrames/debug-3d-ru-800.png) |
| Карта M | chart, view/chart · путь, группа, двери, личные сундуки | [1](screenshots/37a/MapFrames/map-route-3d-800.png) · [2](screenshots/37a/RunUIFrames/chest-map-3d-ru-800.png) |
| Вход и зачистка | threshold, hud · состояние комнаты | [1](screenshots/37a/ThresholdFrames/generated-on-entry-3d.png) · [2](screenshots/37a/ThresholdFrames/generated-on-clear-3d.png) |
| Подсказки F | interaction · сундук, сделка, обычный фонтан и алтарь | [1](screenshots/37a/RelicFrames/chest-hint-800-ru-3d.png) · [2](screenshots/37a/RelicFrames/curse-hint-800-ru-3d.png) · [3](screenshots/37a/RelicFrames/spring1-hint-800-ru-3d.png) · [4](screenshots/37a/TrainingHallFrames/18-altar-3d-ru-800.png) |
| Фонтан и улучшения | rewards · уровень, стоимость и действие Esc | [1](screenshots/37a/RunUIFrames/reward-3d-ru-800.png) |
| Выбор слота, замена | rewards · что заменится, что останется, возврат | [1](screenshots/37a/RunUIFrames/slots-3d-ru-800.png) · [2](screenshots/37a/RunUIFrames/replace-3d-ru-800.png) |
| Меню над предложением | scene, main · скрытие карточек до возврата | [1](screenshots/37a/RunUIFrames/pause-reward-3d-ru-800.png) |
| Проклятый фонтан и Цепи | curse · цена, отказ навсегда и уход до боя | [1](screenshots/37a/ChainsFrames/deal-ru-800-voxel.png) · [2](screenshots/37a/ChainsFrames/low-hp-ru-800-3d.png) · [3](screenshots/37a/RelicFrames/chains-info-800-ru-3d.png) |
| Алтарь | altar · текущий эффект, выбор, замена и предупреждение | [1](screenshots/37a/AltarFrames/cleric-compare-800-ru-3d.png) · [2](screenshots/37a/TrainingPassiveFrames/F-ru-800-3d.png) |
| Сундук | chest · ожидание, замена, повтор и возврат | [1](screenshots/37a/RelicFrames/chest-wait-800-ru-3d.png) · [2](screenshots/37a/RelicFrames/chest-window-800-ru-3d.png) · [3](screenshots/37a/RelicFrames/duplicate-800-ru-3d.png) · [4](screenshots/37a/RelicFrames/chest-refused-800-ru-3d.png) |
| Полигон и карта | training · 18 залов и легенда | [1](screenshots/37a/TrainingFrames/training-800-hub-3d.png) · [2](screenshots/37a/TrainingPassiveFrames/map-ru-800-3d.png) |
| T, герой и босс, навыки | training · класс, фаза и улучшения | [1](screenshots/37a/TrainingFrames/training-800-menu-3d.png) · [2](screenshots/37a/TrainingFrames/training-800-skills-3d.png) |
| T, реликвии и пассивки | training · иконки, ранги и условия | [1](screenshots/37a/RunUIFrames/training-3d-ru-800.png) · [2](screenshots/37a/TrainingPassiveFrames/T-ru-800-3d.png) |
| T, повтор, центр, восстановление и сброс | training · отдельное подтверждение потери сборки | [1](screenshots/37a/RunUIFrames/yard-3d-ru-800.png) · [2](screenshots/37a/RunUIFrames/reset-3d-ru-800.png) |
| Раненые союзники | training · команда wound в зале №4 | [1](screenshots/37a/TrainingHallFrames/04-yard-3d-ru-800.png) |
| Финал полигона | training · повтор или возврат | [1](screenshots/37a/RunUIFrames/training-win-3d-ru-800.png) · [2](screenshots/37a/RunUIFrames/training-loss-3d-ru-800.png) |
| Блокировка прохода | hud · ожидание решения союзника | [1](screenshots/37a/RunUIFrames/blocked-3d-ru-800.png) |
| Смерть, наблюдение и воскрешение | scene, hud · камера союзника, возврат и уведомления | [1](screenshots/37a/RunUIFrames/spectate-3d-ru-800.png) · [2](screenshots/37a/RunUIFrames/revival-3d-ru-800.png) |
| Победа и поражение | hud · выход через Esc | [1](screenshots/37a/RunUIFrames/victory-3d-ru-800.png) · [2](screenshots/37a/RunUIFrames/defeat-3d-ru-800.png) |

## Границы проверки

- Для маршрута от меню до выхода использованы отдельные кадры интерфейса и тесты симуляции, включая `TestFullDungeonVictory` и `TestGroupWipeEndsRun`. Каждый зал полигона проверяется на свежем экземпляре мира. В зале №4 тест отправляет команду ранения и проверяет HP.
- `TestHotbarOrderAndSwap` проверяет геометрию, раскладку, таймер и очистку контроля рывком. `TestRunWindows`, `TestMenuClickGuard`, `TestMapInput`, `TestInventoryReturnAndPriority` и `TestInteractionPriorityAndLid` проверяют сброс окон, захват клика, возврат и выбор F. `TestPersonalChestOnChart` проверяет видимость до посещения и после личной выдачи.
- Разрыв связи и возврат проверяются сетевыми тестами, включая `TestThreeClientsExchangeStateAndReconnect` и `TestQUICFountainReconnect`. Отдельный сервер для этих проверок запускать не нужно.
- Не пройден вручную единый сетевой забег от запуска клиента до финала. Не проверены вручную системный буфер обмена, все сочетания одновременных нажатий и переключение языка при потере связи. Кадры проверены выборочно.


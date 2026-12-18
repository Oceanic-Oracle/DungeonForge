# Этап 1 — заметки для ревью

## Где смотреть

Пути в таблице указаны относительно `internal/`, кроме клиента и документации. Сохранены исходные изменения освещения и сбора группы.

| Файлы | Основные изменения |
|---|---|
| `config/config.go`, `classes/classes.go`, `protocol/types.go` | `Classes`, `Ability`, `RewardWeights`, `SkillID`, `Offer`, `Action`, `PlayerState`, `Snapshot`. Версия протокола 8. |
| `simulation/world.go`, `simulation/fountain.go` | `AddPlayer`, `RemovePlayer`, `Step`, `updateRoomActivation`, `discoverFountain`, `ActivateFountain`, `rollOffer`, `ChooseUpgrade`, `tickSkills`, `checkGroupWipe`, `Snapshot`, `playerState`, `damagePlayer`, `damageEnemy`. |
| `simulation/actions.go`, `simulation/attack_timing.go`, `simulation/skills.go` | `ApplyAction`, `attack`, `updatePlayerAttack`, `cast`, `healTarget`, `applySkill`, `updateSkills`, `summon`, `updateGhosts`, `seekShot`. |
| `simulation/projectiles.go`, `simulation/enemies.go`, `simulation/pack.go`, `simulation/cleric.go`, `ai/archer.go` | `updateProjectiles`, `advanceNet`, `updateTraps`, `selectTarget`, `updateEnemies`, `updateWarrior`, `warriorStrike`, `updateArcher`, `updateCleric`, `Interrupt`. |
| `network/party.go`, `network/server.go`, `cmd/client/main.go` | `leave`, `lobbyRequest`, `Serve`, `broadcastSnapshot`, `personalSnapshot`, ввод и отправка команд с точкой прицела или номером предложения. |
| `render/rewards.go`, `render/hud.go`, `render/icons.go`, `render/language.go`, `render/lobbies.go` | `RewardInput`, `CancelReward`, `drawUpgrade`, `drawAbilities`, `drawHUD`, `drawHealthBars`, `spellIcon`, `eventText`, `browser`. |
| `render/scene.go`, `render/skills.go`, `render/bow.go`, `render/model_helpers.go`, `render/player_models.go`, `render/stylized_actors.go`, `render/stylized_scene.go`, `render/stylized_shaders.go` | `Draw`, `ResetSession`, `drawFountains`, `drawProjectile`, `drawSkills`, `modelTint`, `drawArcherBow`, `drawQuiver`, `drawVoxelLeg`, `drawPlayerModel`, `drawStyledCleric`, шейдер копий. |
| `render/view/abilities.go`, `render/view/interpolation.go`, `render/view/traps.go` | `Assigned`, `AbilityDescription`, `Sample`, `interpolatePlayers`, `TrapVisible`. |
| `README.md` | Управление, награды, переподключение и завершение забега. |

Изменённые и новые тесты перечислены по пакетам.

- `classes/classes_test.go`, `config/config_test.go`.
- `network/integration_test.go`, `network/rewards_test.go`.
- В `simulation/` — `actions_test.go`, `combat_test.go`, `progression_test.go`, `reconnect_test.go`, `review_test.go`, `skills_test.go`, `trap_test.go`, `world_test.go`.
- В `render/` — `graphics_test.go`, `menu_test.go`, `view/abilities_test.go`, `view/traps_test.go`.

## Исправления после ревью

- `waitingForReward` учитывает живых подключённых героев. `moveHero` ограничивает ходьбу и рывок перед входом, а `updateRoomActivation` откладывает бой. `Snapshot.RewardOpen` одинаково управляет панелью и вводом. При возвращении в бой `inCombat` запрещает активацию и получение награды до зачистки.
- `Step` проверяет гибель группы до зачистки. При одновременной гибели последнего героя и последнего врага `checkGroupWipe` выдаёт одно событие `EventDefeat` без победы и наград за бой.

## Принятые решения

- Веса наград за здоровье и ресурс равны 30 каждый. Веса навыков от обычного до легендарного равны 40, 25, 15 и 5. Выбор без повторений использует сид, имя, класс и ID фонтана. Гарантий заполнения слотов нет.
- Исцеление выбирает наименьшую долю HP. Мощный выстрел отбрасывает на 0,9 м. Дальность постановки Града стрел и Святилища равна дальности атаки класса, 15 и 14 м. Требуется прямая видимость. Эгида и Святилище снижают урон последовательно.
- Первая разведка комнаты назначает контрольную точку. Общая гибель завершает забег. Новый забег начинается в новом лобби. Пустое активное лобби хранится в памяти пять минут. Возврат требует прежнего имени и класса. Отключение владельца убирает его призрачных лучников.

## Проверки и ручной сценарий

Успешно выполнены `gofmt`, `go test -count=1 ./...`, `go build ./...` и `git diff --check`. Собраны оба EXE из README. Дополнительно запускались тесты со скрытым окном OpenGL и локальными QUIC-клиентами. Проверены кадры призрачного лучника в обоих режимах, русской панели навыков и выбора награды.

1. Запустить сервер и двух клиентов по README. Выбрать разные классы. На старте проверить пустые Q/E/R, атаку и рывок.
2. Потерять одного героя в первом бою. Выжившим зачистить зал и войти в комнату фонтана. Проверить возвращение союзника с 30% HP и доступность F.
3. Открыть награды обоими игроками. Переподключиться до выбора, сверить три предложения. Выбрать навык цифрой, назначить на R, проверить цену и КД в следующем бою. Повторить подключение и проверить сохранение назначения и использованной чаши.
4. После гибели группы создать новое лобби и проверить сброс. Второй фонтан добавляется только в тесте `TestTwoFountains`. Замену с сохранением КД проверяет `TestReplacementKeepsCooldown`.

Полный ручной забег с несколькими графическими клиентами, игру через интернет и нагрузочные испытания не проводил. Основная карта содержит один фонтан. Модификаторы, проклятые фонтаны, реликвии и пассивки остаются за рамками этапа.

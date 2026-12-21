# №22.1. Попадание волны Моргрейва при встречном движении

Исправь расчёт попадания в internal/simulation/king.go. Прочитай PROMPT_22.md и BOSS_22.md. Сохрани чужие изменения. Коммит не нужен.

## Воспроизведение

На сиде 15 Страж без рывка идёт прямо навстречу волне. За тик координата героя вдоль направления волны меняется с 3,25 до 3,077 м, фронт проходит с 3,2 до 3,467 м. Герой пересекает фронт в центре полосы и сохраняет 180 HP. Ожидается одно попадание на 18 урона и остаток 162 HP.

Добавь этот сценарий в internal/simulation/king_test.go. Убедись, что до исправления он красный.

```go
func TestKingWalkingThroughWave(t *testing.T) {
    w := kingArena(t, protocol.Guardian)
    k, p := w.king, w.Players[1]
    f := protocol.Vec2{X:1}
    k.Direction, k.Length = f, 6
    k.set(protocol.Shockwave,w.Tick,1)
    kingSteps(w,1)
    kingSteps(w,12)
    v := k.Wave
    p.Position = v.Origin.Add(f.Mul(v.Distance+.05))
    p.InvulnerableUntil = 0
    p.Input.Move = f.Mul(-1)
    p.InputAge = 0
    before := p.Resources.HP
    t.Log("before",p.Position.Sub(v.Origin),v.Distance)
    kingSteps(w,1)
    t.Log("after",p.Position.Sub(v.Origin),v.Distance)
    kingSteps(w,10)
    if p.Resources.HP != before-config.KingWaveDamage { t.Fatal(before,p.Resources.HP) }
}
```

## Исправление и проверка

World.Step перемещает игроков до moveWave. Сейчас проверяется только конечная позиция героя внутри пройденной за тик полосы. Учитывай относительное движение центра героя и фронта волны в течение тика. В момент пересечения проверь боковое смещение в пределах ширины и фактическую длину пути волны до стены. Учти последний неполный шаг. Не расширяй зону урона. Сохрани защиту, неуязвимость рывка и максимум одно попадание по герою от одной волны. Не проводи траекторию через телепорт или переподключение.

Проверь встречное движение, неподвижную цель, уход вбок до пересечения, диагональный выход после пересечения, движение за прошедшим фронтом, рывок и остановку у стены. Повтори TestKingParty, TestMazeRoutes и TestMazeQUIC. Обнови BOSS_22.md по фактическим результатам. Баланс отдельно обсудим в №23.

Выполни gofmt для изменённых файлов, go test -count=1 ./..., go build ./..., git diff --check. Пересобери клиент и сервер в bin. Не оставляй сервер в фоне.

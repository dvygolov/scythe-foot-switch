# Scythe USB Foot Switch — утилита настройки

Настройка педали **Scythe USB Foot Switch** (`0426:3011`) без драйверов и без
фирменной утилиты 2009 года. Штатные HID feature-репорты через системный драйвер,
один статический бинарник, MIT.

Windows — полноценное нативное окно; Linux и macOS — консоль (чтение/запись тех же
назначений).

```
$ sfs get
Device: 0426:3011 usage=ff00/0001 feature=8 "MKEYBOARD"
slot 0: raw=06 00 00 29 00 00 00 00  esc                       (mods=0x00 keys=29)
slot 1: raw=06 00 00 29 00 00 00 00  esc                       (mods=0x00 keys=29)
slot 2: raw=06 FF 00 29 00 00 00 00  undefined
slot 3: raw=06 FF 00 29 00 00 00 00  undefined

$ sfs set 1=esc 2=ctrl+shift+a 3=mouse-left
writing:
  slot 1: esc
  slot 2: ctrl+shift+a
  slot 3: mouse-left
done. Re-plug the pedal (or run `sfs restart` as administrator) to apply the new binding.
```

## Зачем

Фирменная утилита Scythe (`pc_keymouse.exe` / `HIDKEYBOARD-2.31 LALA.exe`, 2009–2011,
MFC, 32 бита) на Windows 11 не находит педаль: она перечисляет HID-интерфейсы
через `SetupDiGetClassDevsA` + `SetupDiEnumDeviceInterfaces`, а в Windows 11 24H2
этот вызов для HID-интерфейсов возвращает пустой список. Сама педаль при этом
исправна и работает как клавиатура/мышь — не работает только настройка.

Прошивка управляется простым протоколом: всё общение — 8-байтные feature-репорты
с ID 6 на vendor-интерфейсе `MI_01` (см. [`docs/PROTOCOL.md`](docs/PROTOCOL.md)).
Драйвер и права администратора для этого не нужны.

## Возможности

* `sfs get` / `sfs set` — чтение и запись назначений (Windows, Linux, macOS);
* `sfs gui` — **нативное окно Win32**: «Назначить» → набираете комбинацию,
  кнопки мыши через меню «▾», сохранение одной кнопкой (Windows);
* `sfs hotkey` — тап / двойной тап / долгое нажатие на клавишу, которую посылает
  педаль, с действиями «послать комбинацию» или «запустить программу» (Windows);
* `sfs watch` — глобальный показ нажатий (проверка, что реально посылает педаль);
* `sfs restart` — программное переподключение устройства (`pnputil /restart-device`
  с запросом UAC) вместо «выдерните и вставьте USB» (Windows);
* диагностика HID (Windows): `list`, `info`, `usb` (сырые USB/HID-дескрипторы
  через IOCTL драйвера USB-хаба), `getfeat`, `setfeat`.

## Сборка

```sh
go build -trimpath -ldflags "-H windowsgui -s -w" -o sfs.exe ./cmd/sfs   # Windows
make linux                                                              # Linux
make macos                                                              # macOS (нужен cgo/Xcode)
```

Готовые сборки: [Releases](https://github.com/dvygolov/scythe-foot-switch/releases) —
`sfs-windows-{amd64,arm64}.exe`, `sfs-linux-{amd64,arm64}`, `sfs-macos-{amd64,arm64}`.
Собираются GitHub Actions ([`.github/workflows/build.yml`](.github/workflows/build.yml)).

## Использование

```
sfs get   [--slots N]        прочитать назначения педалей
sfs set   [--clear] 1=esc 2=ctrl+shift+a 3=mouse-right
sfs gui                      нативное окно (Windows)
sfs hotkey --key f15 --tap "keys:esc" --double "keys:ctrl+shift+p" --hold "run:notepad.exe"
sfs watch                    показать все нажатия клавиш (vk/scancode)
sfs restart                  переподключить устройство (UAC)
sfs list | info | usb        диагностика HID/USB (Windows)
sfs getfeat --id 6           прочитать feature-репорт
sfs setfeat --bytes "06 AA FF FF 00 00 00 00"
```

Синтаксис назначений: `esc`, `f5`, `ctrl+shift+a`, `win+l`, `alt+tab`,
`kp_enter`, `pageup`, `mouse-left`, `mouse-middle`, `mouse-double`,
`undefined` (очистить) или сырой код `0x29`.

`--clear` очищает слоты, не указанные в командной строке; без него их текущее
назначение сохраняется.

### Порядок работы

1. Подключите педаль, выполните `sfs get` — увидите текущие назначения.
2. Запишите новое: `sfs set 1=esc` или через `sfs gui`.
3. Переподключите педаль: выдерните USB или выполните `sfs restart`
   (появится запрос UAC).
4. Проверьте: `sfs watch`, нажмите педаль — должна появиться нужная клавиша.

## Длинное и двойное нажатие

Прошивка педали сама по себе не умеет различать жесты: в конфигурации есть только
тип (клавиша/мышь), байт модификаторов и до 5 кодов клавиш — никаких порогов
времени там нет. Жесты делаются на стороне компьютера:

```sh
# 1. педаль отправляет «служебную» клавишу, которую никто не использует
sfs set 1=f15 && sfs restart

# 2. демон превращает её в жесты
sfs hotkey --key f15 \
  --tap    "keys:esc" \
  --double "keys:ctrl+shift+p" \
  --hold   "run:C:\Windows\System32\notepad.exe"
```

`sfs hotkey` перехватывает эту клавишу (приложения её не видят) и по отпусканию
считает жест: короткое нажатие — `--tap`, второе нажатие в пределах
`--double-ms` (по умолчанию 350 мс) — `--double`, удержание дольше `--hold-ms`
(400 мс) — `--hold`. Действия: `keys:<комбинация>` или `run:<команда>`.
`-v` печатает длительность каждого нажатия — так видно, различает ли прошивка
удержание физически.

## Ограничения устройства

* максимум 5 клавиш в комбинации, один байт модификаторов;
* прошивка знает клавиши из диапазона HID 0x00..0x6A (F1..F15, буквы, цифры,
  навигация, цифровой блок) — мультимедийные клавиши и F16+ не поддерживаются;
* нажатие и отпускание педали идут парой (режим «удержания» прошивка не
  поддерживает — отсюда `sfs hotkey`);
* конфигурация вступает в силу только после переподключения USB.

## Права доступа

* **Windows** — ничего не нужно; `sfs restart` (переподключение устройства)
  требует прав администратора и сам показывает UAC.
* **Linux** — `/dev/hidraw*` обычно доступен только root. Поставьте правило:
  `sudo cp udev/99-scythe-foot-switch.rules /etc/udev/rules.d/ && sudo udevadm control --reload-rules && sudo udevadm trigger`.
* **macOS** — при первом обращении система может запросить разрешение
  «Мониторинг ввода» для терминала.

## Как это работает

`internal/hid` — транспорт HID feature-репортов с тремя реализациями:
Windows (`hid.dll` + CfgMgr32), Linux (`/dev/hidraw` + ioctl `HIDIOCGFEATURE`),
macOS (IOKit `IOHIDDeviceSetReport`/`GetReport`).

`internal/winhid` (Windows) — перечисление интерфейсов через CfgMgr32 (потому что
SetupDi на 24H2 не возвращает HID-интерфейсы), `HidP_GetCaps`, строки, feature- и
input-репорты, сырые дескрипторы через драйвер USB-хаба, глобальный хук
клавиатуры, эмуляция ввода, перезапуск устройства и UAC.

`internal/scythe` — протокол педали: чтение/запись слотов, таблица HID usage,
обратное отображение в виртуальные коды клавиш.

`internal/hotkey` — распознавание тапа/двойного/долгого нажатия (покрыто тестами).

`internal/nativeui` — окно на чистом Win32 через syscall (без cgo и без GUI-тулкитов).

`tools/proxy` — отладочные прокси-библиотеки `setupapi.dll` / `hid.dll` (32-бит):
с ними официальная утилита 2009 года запускается на Windows 11 и логирует свой
HID-обмен. Пригодится для дальнейшего реверса.

## Лицензия

MIT. Протокол восстановлен по публичным реализациям
([rgerganov/footswitch](https://github.com/rgerganov/footswitch),
[LEAF241/scythe-footswitch](https://github.com/LEAF241/scythe-footswitch)) и
проверен на реальном устройстве; подробности — в
[`docs/PROTOCOL.md`](docs/PROTOCOL.md) и
[`docs/REVERSE-ENGINEERING.md`](docs/REVERSE-ENGINEERING.md).

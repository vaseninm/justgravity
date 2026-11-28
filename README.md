# justgravity

Локальный патч **Google Antigravity** для macOS и Windows.
Снимает региональное ограничение, заменяя `ineligible` → `inexigible` в бинарнике `language_server`.

---

## Быстрый старт

### macOS

```bash
# 1. Скачайте justgravity из релизов
# 2. Разрешите запуск (одноразово):
xattr -d com.apple.quarantine justgravity

# 3. Установите (патч + автозагрузка + слежение):
./justgravity --install
```

**Перезапустите Antigravity** после установки.

**При первом запуске macOS 13+ покажет диалог** — это защита от записи в `/Applications`:
1. macOS спросит: *«justgravity» хочет управлять приложениями*
2. Нажмите **«Разрешить»** (нужен пароль администратора)
3. Готово — все последующие запуски без диалога

> Если нажали «Отказать» — повторите команду.
> Альтернатива: **Системные настройки → Конфиденциальность и безопасность → Управление приложениями** → добавьте Терминал.

### Windows

```bat
:: 1. Скачайте justgravity.exe из релизов
:: 2. Установите (патч + автозагрузка + слежение):
justgravity.exe --install
```

**Перезапустите Antigravity** после установки.

---

## Если Antigravity установлен не по умолчанию (Windows)

По умолчанию ищется:
```
%LOCALAPPDATA%\Antigravity\resources\bin\language_server.exe
```

Если `--check` показывает «не найден» — укажите путь вручную:

```bat
:: Одноразово:
justgravity.exe --patch --path "C:\Путь\к\language_server.exe"

:: Постоянно (переменная окружения):
setx JUSTGRAVITY_PATH "C:\Путь\к\language_server.exe"
justgravity.exe --check
```

> **macOS**: путь фиксирован (`/Applications/Antigravity.app/...`). `--path` тоже работает.

---

## Команды

| Команда | Описание |
|---------|----------|
| `justgravity --install` | Установить автозагрузку (патч + watch + автозапуск) |
| `justgravity --patch` | Применить патч (одноразово) |
| `justgravity --check` | Проверить, патчен ли файл |
| `justgravity --restore` | Откатить из резервной копии |
| `justgravity --watch` | Режим слежения (автопатч после обновлений) |
| `justgravity --uninstall` | Удалить автозагрузку |
| `justgravity --status` | Состояние автозагрузки |
| `justgravity --path ПУТЬ` | Указать путь к language_server |
| `justgravity --verbose` | Подробный вывод |
| `justgravity --help` | Помощь |

> **Windows**: замените `justgravity` на `justgravity.exe`

---

## Что делает инструмент

1. Находит бинарник `language_server`:
   - **macOS**: `/Applications/Antigravity.app/Contents/Resources/bin/language_server`
   - **Windows**: `%LOCALAPPDATA%\Antigravity\resources\bin\language_server.exe`
   - или кастомный путь через `--path` / `JUSTGRAVITY_PATH`

2. Заменяет все вхождения `ineligible` → `inexigible` (одинаковая длина, размер файла не меняется).

3. Создаёт резервную копию (один раз):
   - **macOS**: `/tmp/ag_language_server.orig`
   - **Windows**: `%TEMP%\ag_language_server.orig`

4. **macOS**: Переподписывает app bundle (ad-hoc), чтобы macOS не убивал приложение.

5. Идемпотентен: повторный запуск не меняет файл.

---

## Автозагрузка

### macOS (LaunchAgent)

`--install` создаёт `~/Library/LaunchAgents/com.user.justgravity.plist`:
- Запускает `justgravity --watch` при входе в систему
- Автоматически перепатчивает после обновлений Antigravity
- Логи: `~/.justgravity.log`, ошибки: `~/.justgravity.err.log`

### Windows (Registry Run key)

`--install` добавляет запись в `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`:
- Запускает `justgravity.exe --watch` при входе в систему
- Автоматически перепатчивает после обновлений Antigravity
- Логи: `~/.justgravity.log`, ошибки: `~/.justgravity.err.log`

Удалить автозагрузку:

```bash
# macOS
justgravity --uninstall

# Windows
justgravity.exe --uninstall
```

Проверить состояние:

```bash
# macOS
justgravity --status

# Windows
justgravity.exe --status
```

---

## Важно

- Патч снимает **локальную** проверку. Если сервер Google ответит 400 «User location is not supported» — нужен **VPN** (отдельная задача).

---

## Ограничения

- Патчится только `language_server` (Electron Framework не трогаем).
- `https_proxy` не меняется (не требуется для локального обхода).
- Резервная копия хранится в `/tmp` (очищается при перезагрузке). Для отката после перезагрузки нужна повторная установка Antigravity.

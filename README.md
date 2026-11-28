# justgravity

Локальный патч **Google Antigravity** для macOS и Windows.
Снимает региональное ограничение, заменяя `ineligible` → `inexigible` в бинарнике `language_server`.

---

## Быстрый старт

### macOS

```bash
# 1. Скачайте ag-unlock из релизов
# 2. Разрешите запуск:
xattr -d com.apple.quarantine ag-unlock

# 3. Примените патч:
./ag-unlock

# 4. (Опционально) Установите автозагрузку:
./ag-unlock --install
```

### Windows

```bat
:: 1. Скачайте ag-unlock.exe из релизов
:: 2. Примените патч:
ag-unlock.exe

:: 3. (Опционально) Установите автозагрузку:
ag-unlock.exe --install
```

---

## Команды

| Команда | Описание |
|---------|----------|
| `ag-unlock` / `ag-unlock.exe` | Применить патч |
| `ag-unlock --check` / `ag-unlock.exe --check` | Проверить, патчен ли файл |
| `ag-unlock --restore` / `ag-unlock.exe --restore` | Откатить из резервной копии |
| `ag-unlock --watch` / `ag-unlock.exe --watch` | Режим слежения (автопатч после обновлений) |
| `ag-unlock --install` / `ag-unlock.exe --install` | Установить автозагрузку |
| `ag-unlock --uninstall` / `ag-unlock.exe --uninstall` | Удалить автозагрузку |
| `ag-unlock --status` / `ag-unlock.exe --status` | Состояние автозагрузки |
| `ag-unlock --verbose` / `ag-unlock.exe --verbose` | Подробный вывод |
| `ag-unlock --help` / `ag-unlock.exe --help` | Помощь |

> **macOS**: `ag-unlock`  
> **Windows**: `ag-unlock.exe`

---

## Что делает инструмент

1. Находит бинарник `language_server`:
   - **macOS**: `/Applications/Antigravity.app/Contents/Resources/bin/language_server`
   - **Windows**: `%LOCALAPPDATA%\Antigravity\resources\bin\language_server.exe`

2. Заменяет все вхождения `ineligible` → `inexigible` (одинаковая длина, размер файла не меняется).

3. Создаёт резервную копию (один раз):
   - **macOS**: `/tmp/ag_language_server.orig`
   - **Windows**: `%TEMP%\ag_language_server.orig`

4. **macOS**: Переподписывает app bundle (ad-hoc), чтобы macOS не убивал приложение.

5. Идемпотентен: повторный запуск не меняет файл.

---

## Автозагрузка

### macOS (LaunchAgent)

`--install` создаёт `~/Library/LaunchAgents/com.user.agpatch.plist`:
- Запускает `ag-unlock --watch` при входе в систему
- Автоматически перепатчивает после обновлений Antigravity
- Логи: `~/.agpatch.log`, ошибки: `~/.agpatch.err.log`

### Windows (Registry Run key)

`--install` добавляет запись в `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`:
- Запускает `ag-unlock.exe --watch` при входе в систему
- Автоматически перепатчивает после обновлений Antigravity
- Логи: `~/.agpatch.log`, ошибки: `~/.agpatch.err.log`

Удалить автозагрузку:

```bash
# macOS
ag-unlock --uninstall

# Windows
ag-unlock.exe --uninstall
```

Проверить состояние:

```bash
# macOS
ag-unlock --status

# Windows
ag-unlock.exe --status
```

---

## Важно

### macOS
- **macOS 13+** не даёт скрипту писать в `/Applications` напрямую (App Management).
- Первый запуск — через `sudo` или диалог macOS (разрешите «Управление приложениями» для Терминала).
- После патча **перезапустите Antigravity**.

### Windows
- Путь `%LOCALAPPDATA%\Antigravity\resources\bin\language_server.exe` может отличаться в зависимости от версии.
- Если `--check` показывает «не найден» — проверьте фактический путь установки Antigravity.
- После патча **перезапустите Antigravity**.

### Общие
- После обновления Antigravity (App Store / встроить) `language_server` перезаписывается.
  Если установлена автозагрузка (`--install`) — патч применится автоматически.
- Патч снимает **локальную** проверку. Если сервер Google ответит 400 «User location is not supported» — нужен прокси/DNS (отдельная задача).

---

## Ограничения

- Патчится только `language_server` (Electron Framework не трогаем).
- `https_proxy` не меняется (не требуется для локального обхода).
- Резервная копия хранится в `/tmp` (очищается при перезагрузке). Для отката после перезагрузки нужна повторная установка Antigravity.

# antigravity-unlocker

Локальный патч **Google Antigravity** для macOS (13+) и Windows.
Заменяет `ineligible` → `inexigible` в бинарнике `language_server`, снимая локальную проверку регионального ограничения.

## Что делает

- **macOS**: находит `/Applications/Antigravity.app/Contents/Resources/bin/language_server`.
- **Windows**: находит `%LOCALAPPDATA%\Antigravity\resources\bin\language_server.exe`.
- Заменяет все вхождения строки `ineligible` на `inexigible` (одинаковая длина, размер файла не меняется).
- Создаёт резервную копию в `/tmp/ag_language_server.orig` (один раз).
- Идемпотентен: повторный запуск не меняет файл.
- Режим `--watch`: отслеживает изменения `language_server` (polling, 15с) и автоматически патчит после обновления Antigravity.

## Установка

### macOS

```bash
cd /Users/m.vasenin/Projects/antigravity-unlocker
go build -o ag-unlock .
```

### Windows

```bash
cd C:\path\to\antigravity-unlocker
go build -o ag-unlock.exe .
```

Или скачать готовый `ag-unlock.exe` (cross-compiled).

## Использование

```bash
ag-unlock            # Патч (ineligible → inexigible)
ag-unlock --check    # Проверить состояние
ag-unlock --restore  # Откат из резервной копии
ag-unlock --watch    # Режим слежения (polling, 15с)
ag-unlock --verbose  # Подробный вывод
```

### Автозагрузка

```bash
ag-unlock --install    # Установить автозагрузку (watch + автозапуск)
ag-unlock --uninstall  # Удалить автозагрузку
ag-unlock --status     # Состояние автозагрузки
```

#### macOS (LaunchAgent)

`--install`:
1. Находит путь к текущему бинарнику.
2. Создаёт `~/Library/LaunchAgents/com.user.agpatch.plist`.
3. Выгружает старую запись из launchd (`launchctl bootout gui/501/com.user.agpatch`) — иначе `launchctl load` создаст конфликтующую запись.
4. Загружает через `launchctl load`.
5. При каждом запуске macOS `ag-unlock` работает в фоне в режиме `--watch`, автоматически патчит `language_server` после обновления Antigravity.

#### Windows (Registry Run key)

`--install`:
1. Запускает watch процесс в фоне.
2. Добавляет запись в `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` (автозапуск при входе).
3. При каждом входе в Windows `ag-unlock` работает в фоне в режиме `--watch`, автоматически патчит `language_server` после обновления Antigravity.

Логи: `~/.agpatch.log`, ошибки: `~/.agpatch.err.log` (в домашнем каталоге пользователя).

Удалить:

```bash
ag-unlock --uninstall
```

Проверить состояние:

```bash
ag-unlock --status
```

## Важное

- **macOS 13+** не даёт скрипту писать в `/Applications` напрямую (App Management).
- Первый запуск — через `sudo` или диалог macOS (разрешите «Управление приложениями» для Терминала/скрипта).
- **Windows**: путь `%LOCALAPPDATA%\Antigravity\resources\bin\language_server.exe` может отличаться в зависимости от версии — проверьте с `ag-unlock --check`.
- После обновления Antigravity (App Store / встроить) `language_server` перезаписывается — `--watch` перепатчит автоматически.
- Патч снимает **локальную** проверку. Если сервер Google ответит 400 «User location is not supported», нужен прокси/DNS (отдельная задача).

## Ограничения

- Только `language_server` (не Electron Framework — там стандартные строки Chromium, трогать нельзя).
- `https_proxy` не меняется (не требуется для локального обхода).
- Резервная копия хранится в `/tmp` (очищается при перезагрузке) — для отката после перезагрузки нужна повторная установка Antigravity.

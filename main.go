// justgravity — локальный патч Antigravity для macOS и Windows.
// Заменяет ineligible → inexigible в language_server.
//
// Основной сценарий:
//
//	justgravity --install  — установить автозагрузку (патч + watch + автозапуск)
//
// Команды:
//
//	justgravity --patch    — патч (идемпотентно)
//	justgravity --check    — проверить, патчен ли
//	justgravity --restore  — откатить из резервной копии
//	justgravity --watch    — режим слежения (polling, 15с)
//	justgravity --verbose  — подробный вывод
//
// Автозагрузка:
//
//	justgravity --install   — установить автозагрузку (watch + автозапуск)
//	justgravity --uninstall — удалить автозагрузку
//	justgravity --status    — состояние автозагрузки
package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	backupName = "ag_language_server.orig"
	pollSec    = 15
	agentLabel = "com.user.justgravity"
)

var (
	appPath    string
	lsPath     string
	backupPath string
	agentPath  string
	logPath    string
	errPath    string
	verbose    bool
	isWindows  = false
	customPath string
)

func init() {
	backupPath = filepath.Join(os.TempDir(), backupName)
	home, _ := os.UserHomeDir()

	if runtime.GOOS == "windows" {
		isWindows = true
		// Windows: %LOCALAPPDATA%\Antigravity\resources\bin\language_server.exe
		appPath = filepath.Join(home, "AppData", "Local", "Antigravity")
		lsPath = filepath.Join(appPath, "resources", "bin", "language_server.exe")
		// Логи в домашнем каталоге.
		logPath = filepath.Join(home, ".justgravity.log")
		errPath = filepath.Join(home, ".justgravity.err.log")
	} else {
		// macOS/Linux: /Applications/Antigravity.app/Contents/Resources/bin/language_server
		appPath = "/Applications/Antigravity.app"
		lsPath = filepath.Join(appPath, "Contents", "Resources", "bin", "language_server")
		// LaunchAgent (macOS) или systemd (Linux) — пока только macOS.
		agentPath = filepath.Join(home, "Library", "LaunchAgents", agentLabel+".plist")
		// Логи в домашнем каталоге.
		logPath = filepath.Join(home, ".justgravity.log")
		errPath = filepath.Join(home, ".justgravity.err.log")
	}

	// Кастомный путь (env JUSTGRAVITY_PATH > flag --path).
	if p := os.Getenv("JUSTGRAVITY_PATH"); p != "" {
		customPath = p
	}
}

func logf(format string, args ...any) {
	fmt.Printf(format+"\n", args...)
}

func verbosef(format string, args ...any) {
	if verbose {
		logf(format, args...)
	}
}

// sha256File — хеш файла (стриминг, 1 МБ за раз).
func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 1<<20)
	if _, err := io.CopyBuffer(h, f, buf); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// countIneligible — сколько вхождений b"ineligible" в файле (стриминг).
func countIneligible(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return 0, err
	}
	return strings.Count(string(data), "ineligible"), nil
}

// isPatched — патчен ли файл (нет ни одного "ineligible").
func isPatched(path string) bool {
	n, err := countIneligible(path)
	if err != nil {
		return false
	}
	return n == 0
}

// doPatch — применяет патч ineligible → inexigible (идемпотентно).
func doPatch() error {
	if !fileExists(lsPath) {
		return fmt.Errorf("не найден: %s", lsPath)
	}

	// Резервная копия (один раз).
	if !fileExists(backupPath) {
		logf("ℹ️  Создаю резервную копию → %s", backupPath)
		if err := copyFile(lsPath, backupPath); err != nil {
			return fmt.Errorf("резервная копия: %w", err)
		}
	}

	// Читаем, патчим.
	data, err := os.ReadFile(lsPath)
	if err != nil {
		return fmt.Errorf("чтение: %w", err)
	}
	newData := []byte(strings.ReplaceAll(string(data), "ineligible", "inexigible"))
	alreadyPatched := len(newData) == len(data) && string(newData) == string(data)
	if alreadyPatched {
		logf("ℹ️  Файл уже патчен (ineligible не найдено)")
	} else {
		replaced := strings.Count(string(data), "ineligible")
		verbosef("📝 Замена %d вхождений ineligible → inexigible", replaced)

		// Атомарная замена: mktemp в /tmp, затем os.Rename.
		tmp, err := os.CreateTemp("", "ag-patch-*.bin")
		if err != nil {
			return fmt.Errorf("mktemp: %w", err)
		}
		tmpPath := tmp.Name()
		defer os.Remove(tmpPath)

		if _, err := tmp.Write(newData); err != nil {
			tmp.Close()
			return fmt.Errorf("запись tmp: %w", err)
		}
		if err := tmp.Close(); err != nil {
			return fmt.Errorf("закрытие tmp: %w", err)
		}

		// Сохраняем права.
		st, err := os.Stat(lsPath)
		if err == nil {
			os.Chmod(tmpPath, st.Mode())
		}

		if err := os.Rename(tmpPath, lsPath); err != nil {
			// Fallback: cp + chmod (если rename не сработал из-за App Management).
			verbosef("⚠️  rename не сработал, пробую cp: %v", err)
			if cpErr := copyFileToPath(tmpPath, lsPath); cpErr == nil {
				os.Chmod(lsPath, os.FileMode(0o755))
				logf("✅ Патч применён (через cp): %d вхождений", replaced)
			} else {
				return fmt.Errorf("rename: %v; cp: %v (разрешите «Управление приложениями» в Системных настройках)", err, cpErr)
			}
		} else {
			logf("✅ Патч применён (rename): %d вхождений", replaced)
		}
	}

	// Переподписываем application bundle (ad-hoc), иначе macOS SIGKILL.
	// Только если файл реально изменился. Windows: подпись не требуется.
	if !isWindows && !alreadyPatched {
		logf("📝 Переподписываю %s (ad-hoc)...", appPath)
		if err := reSignApp(appPath); err != nil {
			logf("⚠️  codesign: %v (Antigravity может не запуститься)", err)
		} else {
			logf("✅ Подпись обновлена. Перезапустите Antigravity.")
		}
	}
	return nil
}

// doRestore — откат из резервной копии.
func doRestore() error {
	if !fileExists(backupPath) {
		return fmt.Errorf("нет резервной копии: %s", backupPath)
	}
	if !fileExists(lsPath) {
		return fmt.Errorf("не найден: %s", lsPath)
	}

	tmp, err := os.CreateTemp("", "ag-restore-*.bin")
	if err != nil {
		return fmt.Errorf("mktemp: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if err := copyFileTo(backupPath, tmp); err != nil {
		tmp.Close()
		return fmt.Errorf("копия: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("закрытие tmp: %w", err)
	}

	st, _ := os.Stat(lsPath)
	if st != nil {
		os.Chmod(tmpPath, st.Mode())
	}

	if err := os.Rename(tmpPath, lsPath); err != nil {
		// Fallback: cp (если rename не сработал из-за занятого файла).
		verbosef("⚠️  rename не сработал, пробую cp: %v", err)
		if cpErr := copyFileToPath(tmpPath, lsPath); cpErr == nil {
			os.Chmod(lsPath, os.FileMode(0o755))
			logf("✅ Откат из %s (через cp)", backupPath)
		} else {
			return fmt.Errorf("rename: %v; cp: %v (закройте Antigravity и повторите)", err, cpErr)
		}
	} else {
		logf("✅ Откат из %s", backupPath)
	}

	// На macOS переподписываем после отката.
	if !isWindows {
		logf("📝 Переподписываю %s (ad-hoc)...", appPath)
		if err := reSignApp(appPath); err != nil {
			logf("⚠️  codesign: %v", err)
		}
	}
	return nil
}

// doCheck — проверить состояние.
func doCheck() error {
	if !fileExists(lsPath) {
		return fmt.Errorf("не найден: %s", lsPath)
	}
	n, err := countIneligible(lsPath)
	if err != nil {
		return err
	}
	if n == 0 {
		logf("✅ Патчен (ineligible = 0)")
	} else {
		logf("⚠️  Не патчен (ineligible = %d)", n)
	}
	return nil
}

// doWatch — режим слежения (polling).
func doWatch() error {
	logf("👁  Режим слежения (polling, %ds). Ctrl+C для выхода.", pollSec)

	// Проверяем, существует ли целевой файл.
	if !fileExists(lsPath) {
		logf("⚠️  Целевой файл не найден: %s", lsPath)
		logf("   Убедитесь, что Antigravity установлен и путь верный.")
		logf("   Работаю в режиме ожидания...")
	}

	lastHash := ""
	if fileExists(lsPath) {
		lastHash, _ = sha256File(lsPath)
		// Если файл не патчен — патчим сразу.
		if lastHash != "" && !isPatched(lsPath) {
			logf("\n📝 Файл не патчен — применяю патч...")
			if err := doPatch(); err != nil {
				logf("   ❌ Ошибка: %v", err)
			} else {
				// Обновляем hash после патча.
				lastHash, _ = sha256File(lsPath)
			}
		}
	}

	for {
		if fileExists(lsPath) {
			cur, err := sha256File(lsPath)
			if err != nil {
				verbosef("   Ошибка хеша: %v", err)
			} else if cur != lastHash {
				lastHash = cur
				logf("\n🔄 Обнаружено изменение: %s", lsPath)
				if isPatched(lsPath) {
					logf("   Уже патчен — пропускаю")
				} else {
					logf("   Патчу...")
					if err := doPatch(); err != nil {
						logf("   ❌ Ошибка: %v", err)
					} else {
						// Обновляем hash после патча.
						lastHash, _ = sha256File(lsPath)
					}
				}
			}
		} else {
			// Файл пропал — обновляем lastHash, чтобы при появлении файла
			// он был патчен.
			if lastHash != "" {
				verbosef("   Файл не найден, жду...")
				lastHash = ""
			}
		}
		time.Sleep(time.Duration(pollSec) * time.Second)
	}
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// ---------- LaunchAgent (автозагрузка) ----------

const agentPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>com.user.justgravity</string>
	<key>ProgramArguments</key>
	<array>
		<string>__BIN_PATH__</string>
		<string>--watch</string>
		<string>--verbose</string>
	</array>
	<key>RunAtLoad</key><true/>
	<key>KeepAlive</key><true/>
	<key>StandardOutPath</key><string>__LOG_PATH__</string>
	<key>StandardErrorPath</key><string>__ERR_PATH__</string>
</dict>
</plist>
`

// doInstall — устанавливает автозагрузку (LaunchAgent на macOS, Registry на Windows).
func doInstall() error {
	// Проверяем, установлен ли Antigravity.
	if !fileExists(lsPath) {
		return fmt.Errorf("Antigravity не найден: %s\n   Установите Antigravity и повторите.", lsPath)
	}

	// Путь к текущему бинарнику.
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("os.Executable: %w", err)
	}
	self, err = filepath.EvalSymlinks(self)
	if err != nil {
		return fmt.Errorf("EvalSymlinks: %w", err)
	}
	logf("ℹ️  Бинарник: %s", self)

	if isWindows {
		return doInstallWindows(self)
	}
	return doInstallMacOS(self)
}

// doInstallMacOS — устанавливает LaunchAgent (macOS).
func doInstallMacOS(self string) error {
	// Каталог LaunchAgents.
	agentDir := filepath.Dir(agentPath)
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", agentDir, err)
	}

	// Генерируем plist.
	plist := strings.ReplaceAll(agentPlist, "__BIN_PATH__", self)
	plist = strings.ReplaceAll(plist, "__LOG_PATH__", logPath)
	plist = strings.ReplaceAll(plist, "__ERR_PATH__", errPath)
	if err := os.WriteFile(agentPath, []byte(plist), 0o644); err != nil {
		return fmt.Errorf("запись plist: %w", err)
	}
	logf("✅ LaunchAgent: %s", agentPath)

	// Выгружаем старую запись (если есть) — иначе launchctl load
	// создаст конфликтующую запись со статусом "spawn scheduled".
	if err := launchctlBootout(agentLabel); err != nil {
		logf("ℹ️  bootout (старая запись): %v (продолжаю)", err)
	}

	// Загружаем.
	if err := launchctlLoad(agentPath); err != nil {
		return fmt.Errorf("launchctl load: %w", err)
	}
	logf("✅ Автозагрузка установлена. Патч будет применяться автоматически.")
	logf("   Лог: %s", logPath)
	logf("   Ошибки: %s", errPath)
	return nil
}

// doInstallWindows — устанавливает автозагрузку через Registry Run key (Windows).
func doInstallWindows(self string) error {
	// Запускаем watch процесс в фоне.
	logf("ℹ️  Запускаю watch процесс...")
	cmd := exec.Command(self, "--watch", "--verbose")
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start watch: %w", err)
	}

	// Добавляем в Registry Run key (автозапуск при входе).
	logf("ℹ️  Добавляю в Registry Run key...")
	regCmd := exec.Command("reg", "add",
		"HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run",
		"/v", "justgravity",
		"/t", "REG_SZ",
		"/d", fmt.Sprintf("\"%s\" --watch --verbose", self),
		"/f",
	)
	out, err := regCmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("reg add: %s: %s", err, strings.TrimSpace(string(out)))
	}
	logf("✅ Автозагрузка установлена (Registry Run key).")
	logf("   Патч будет применяться автоматически.")
	logf("   Лог: %s", logPath)
	logf("   Ошибки: %s", errPath)
	return nil
}

// doUninstall — удаляет автозагрузку (LaunchAgent на macOS, Registry на Windows).
func doUninstall() error {
	if isWindows {
		return doUninstallWindows()
	}
	return doUninstallMacOS()
}

// doUninstallMacOS — удаляет LaunchAgent.
func doUninstallMacOS() error {
	if !fileExists(agentPath) {
		logf("ℹ️  LaunchAgent не найден: %s", agentPath)
		return nil
	}
	// Выгружаем.
	if err := launchctlUnload(agentPath); err != nil {
		logf("⚠️  launchctl unload: %v (продолжаю)", err)
	}
	// Удаляем файл.
	if err := os.Remove(agentPath); err != nil {
		return fmt.Errorf("удаление plist: %w", err)
	}
	logf("✅ Автозагрузка удалена.")
	return nil
}

// doUninstallWindows — удаляет автозагрузку из Registry Run key (Windows).
func doUninstallWindows() error {
	// Удаляем из Registry Run key.
	logf("ℹ️  Удаляю из Registry Run key...")
	regCmd := exec.Command("reg", "delete",
		"HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run",
		"/v", "justgravity",
		"/f",
	)
	out, err := regCmd.CombinedOutput()
	if err != nil {
		logf("⚠️  reg delete: %s: %s (продолжаю)", err, strings.TrimSpace(string(out)))
	}
	logf("✅ Автозагрузка удалена.")
	return nil
}

// doStatus — состояние автозагрузки.
func doStatus() error {
	if isWindows {
		return doStatusWindows()
	}
	return doStatusMacOS()
}

// doStatusMacOS — состояние LaunchAgent.
func doStatusMacOS() error {
	if !fileExists(agentPath) {
		logf("ℹ️  LaunchAgent не установлен: %s", agentPath)
		return nil
	}
	logf("✅ LaunchAgent установлен: %s", agentPath)
	// Проверяем, запущен ли.
	out, err := exec.Command("launchctl", "list", agentLabel).Output()
	if err != nil {
		logf("⚠️  Не запущен (launchctl list: %v)", err)
	} else {
		logf("   launchctl list: %s", strings.TrimSpace(string(out)))
	}
	logf("   Лог: %s", logPath)
	logf("   Ошибки: %s", errPath)
	return nil
}

// doStatusWindows — состояние автозагрузки (Windows).
func doStatusWindows() error {
	// Проверяем, есть ли запись в Registry Run key.
	regCmd := exec.Command("reg", "query",
		"HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run",
		"/v", "justgravity",
	)
	out, err := regCmd.CombinedOutput()
	if err != nil {
		logf("⚠️  Автозагрузка не установлена (Registry Run key не найден)")
	} else {
		logf("✅ Автозагрузка установлена (Registry Run key)")
		logf("   %s", strings.TrimSpace(string(out)))
	}
	logf("   Лог: %s", logPath)
	logf("   Ошибки: %s", errPath)
	return nil
}

func launchctlLoad(p string) error {
	cmd := exec.Command("launchctl", "load", p)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func launchctlUnload(p string) error {
	cmd := exec.Command("launchctl", "unload", p)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// launchctlBootout — удаляет старую запись launchd по label'ю (gui/501).
// launchctl load не удаляет существующую запись — она конфликтует.
func launchctlBootout(lbl string) error {
	cmd := exec.Command("launchctl", "bootout", "gui/501/"+lbl)
	out, err := cmd.CombinedOutput()
	if err != nil {
		// Не критично — может быть просто нечего удалять.
		return fmt.Errorf("%s: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// reSignApp — переподписывает language_server (ad-hoc) + application bundle.
// macOS 11+ убивает (SIGKILL) бинарники, если их кодовая подпись невалидна
// (файл изменён после подписи). Ad-hoc подпись (--sign -) снимает блокировку.
// language_server подписан Google (EQHXZ8M8AV) отдельно — его нужно
// переподписать первым, потом app bundle.
func reSignApp(appPath string) error {
	// 1. Переподписываем сам language_server (ad-hoc).
	verbosef("   codesign language_server...")
	cmd1 := exec.Command("codesign", "--force", "--sign", "-", lsPath)
	out1, err1 := cmd1.CombinedOutput()
	if err1 != nil {
		return fmt.Errorf("codesign language_server: %s: %s", err1, strings.TrimSpace(string(out1)))
	}

	// 2. Переподписываем application bundle (ad-hoc, --deep).
	verbosef("   codesign app bundle...")
	cmd2 := exec.Command("codesign", "--force", "--deep", "--sign", "-", appPath)
	out2, err2 := cmd2.CombinedOutput()
	if err2 != nil {
		return fmt.Errorf("codesign app bundle: %s: %s", err2, strings.TrimSpace(string(out2)))
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	buf := make([]byte, 1<<20)
	if _, err := io.CopyBuffer(out, in, buf); err != nil {
		return err
	}
	return out.Close()
}

func copyFileTo(src string, dst *os.File) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	buf := make([]byte, 1<<20)
	_, err = io.CopyBuffer(dst, in, buf)
	return err
}

// copyFileToPath — копирует src → dst (перезаписывает dst).
func copyFileToPath(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	buf := make([]byte, 1<<20)
	_, err = io.CopyBuffer(out, in, buf)
	return err
}

func main() {
	args := os.Args[1:]
	verbose = false
	mode := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--patch":
			mode = "patch"
		case "--check":
			mode = "check"
		case "--restore":
			mode = "restore"
		case "--watch":
			mode = "watch"
		case "--verbose":
			verbose = true
		case "--install":
			mode = "install"
		case "--uninstall":
			mode = "uninstall"
		case "--status":
			mode = "status"
		case "--path":
			if i+1 < len(args) {
				i++
				customPath = args[i]
			} else {
				logf("Ошибка: --path требует аргумент")
				os.Exit(1)
			}
		case "--help", "-h":
			printUsage()
			return
		default:
			logf("Неизвестный флаг: %s (см. --help)", args[i])
			os.Exit(1)
		}
	}

	// Применяем кастомный путь.
	if customPath != "" {
		lsPath = customPath
		// appPath — родитель каталога, содержащий bin/
		// macOS: /Applications/Antigravity.app
		// Windows: %LOCALAPPDATA%\Antigravity
		// Для reSignApp нужно корневой .app (macOS) или каталог установки (Windows).
		dir := filepath.Dir(lsPath) // .../bin
		_ = dir
		if !isWindows {
			// macOS: поднимаемся до .app
			// lsPath = /Applications/Antigravity.app/Contents/Resources/bin/language_server
			// appPath = /Applications/Antigravity.app
			parts := strings.Split(lsPath, string(filepath.Separator))
			for j := len(parts) - 1; j >= 0; j-- {
				if strings.HasSuffix(parts[j], ".app") {
					appPath = filepath.Join(parts[:j+1]...)
					break
				}
			}
			if appPath == "" {
				appPath = lsPath
			}
		} else {
			// Windows: lsPath = %LOCALAPPDATA%\Antigravity\resources\bin\language_server.exe
			// appPath = %LOCALAPPDATA%\Antigravity
			appPath = filepath.Dir(filepath.Dir(filepath.Dir(lsPath)))
		}
		verbosef("ℹ️  Кастомный путь: %s", lsPath)
	}

	if mode == "" {
		printUsage()
		return
	}

	var err error
	switch mode {
	case "patch":
		err = doPatch()
	case "check":
		err = doCheck()
	case "restore":
		err = doRestore()
	case "watch":
		err = doWatch()
	case "install":
		err = doInstall()
	case "uninstall":
		err = doUninstall()
	case "status":
		err = doStatus()
	}
	if err != nil {
		logf("❌ %v", err)
		os.Exit(1)
	}
}

func printUsage() {
	osName := "macOS"
	if isWindows {
		osName = "Windows"
	}
	autoStartType := "LaunchAgent"
	if isWindows {
		autoStartType = "Registry Run key"
	}
	fmt.Printf(`justgravity — локальный патч Antigravity (%s)

Основной сценарий:
  justgravity --install   Установить автозагрузку (патч + watch + автозапуск)

Команды:
  justgravity --patch    Применить патч (ineligible → inexigible)
  justgravity --check    Проверить состояние
  justgravity --restore  Откат из резервной копии
  justgravity --watch    Режим слежения (polling, 15с)
  justgravity --verbose  Подробный вывод
  justgravity --path ПУТЬ  Указать путь к language_server

Автозагрузка (%s):
  justgravity --install   Установить автозагрузку (watch + автозапуск)
  justgravity --uninstall Удалить автозагрузку
  justgravity --status    Состояние автозагрузки

Целевой файл: %s
Резервная копия: %s
`, osName, autoStartType, lsPath, backupPath)
}

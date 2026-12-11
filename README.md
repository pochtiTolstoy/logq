# LogQ

Параллельный анализатор логов CI с CLI на Go и движком на C++.

## Сборка

Нужны Make, Go 1.22+ и GCC 14+ с поддержкой C++23 и OpenMP. Команды ниже запускаются из корня репозитория.

```sh
make
```

## Быстрый старт

Эти команды работают с примером из репозитория сразу после сборки.

```sh
./build/logq --help
./build/logq --overview res/archive_cpp2.tar.gz --all
./build/logq --grep -n --max-matches 3 'ERROR|WARN' res/archive_cpp2.tar.gz
./build/logq --diagnose --config examples/diagnose/sample-archive.yaml res/archive_cpp2.tar.gz
```

## Свои логи

`overview` показывает размеры, число строк, ошибки и предупреждения по файлам. `grep` ищет буквальные подстроки. `diagnose` применяет правила из YAML и прикладывает найденные строки к отчёту.

Все три команды принимают каталог или архив `.tar.gz` и поддерживают `--workers N` и `--workers=N`. По умолчанию число воркеров берётся из `GOMAXPROCS`. `--workers 1` включает последовательную обработку.

```sh
./build/logq --overview ./logs --all --workers=4
./build/logq --grep -n --workers 4 ERROR ./logs
./build/logq --diagnose --config ./profile.yaml --workers=4 --timings ./logs
```

Для диагностики укажи пути к файлам относительно корня входных логов. Пример профиля с источниками, сигналами и правилами есть в [sample-archive.yaml](examples/diagnose/sample-archive.yaml). `--timings` отдельно показывает время поиска.

### Замеры с Hyperfine

Подставь путь к каталогу со своими логами. Hyperfine покажет среднее время полной команды с одним и четырьмя воркерами.

```sh
hyperfine --warmup 2 --runs 10 --shell=none --output=pipe \
  './build/logq --overview ./logs --all --workers=1' \
  './build/logq --overview ./logs --all --workers=4'
```

В [отчёте](report.pdf) и [презентации](presentation.pdf) описаны исходные эксперименты учебного проекта.

## Тесты

Для тестов C++ нужны GoogleTest и `pkg-config`.

```sh
make test     # C++ и Go
make cpp-test # только C++
```

## Отладка CLI

Собери отладочную версию и остановись на `main` в Go. Пример использует рабочую команду `--grep` и тестовый архив.

```sh
make debug
gdb -ex 'break main.main' -ex run --args ./build/logq-debug \
  --grep -n ERROR res/archive_cpp2.tar.gz
```

## Стенды, отладка и замеры C++

Последовательный анализ файла

```sh
make overview-demo
make overview-demo OVERVIEW_FILE=/path/to/file.log
```

Отладка

```sh
make overview-demo-debug
```

Анализ диапазона байтов и отладка

```sh
make overview-range-demo OVERVIEW_BEGIN=0 OVERVIEW_END=20
make overview-range-demo-debug OVERVIEW_BEGIN=0 OVERVIEW_END=20
```

Стенд общего интерфейса

```sh
make overview-api-demo
```

Отладка

```sh
make overview-api-demo-debug
```

Нативный пример grep и отладка

```sh
make grep-demo
make grep-demo-debug
```

Бенчмарк overview, раскидывает файлы по ядрам, прогрев и 7 замеров каждого режима

```sh
make overview-bench BENCH_WORKERS=1,2,4,8 BENCH_FILES="/path/to/logs/*.txt"
make overview-bench-debug BENCH_WORKERS=2
```

Скалярный поиск по набору буквальных шаблонов для сравнения с токенизацией

```sh
make overview-bench BENCH_ANALYZER=candidates BENCH_FILES="/path/to/logs/*.txt"
make overview-bench-debug BENCH_ANALYZER=candidates BENCH_WORKERS=2
```

literal_matcher подготавливает шаблоны один раз и поддерживает подстроки или целые ASCII токены
Overview передаёт ему ERROR WARN и WARNING
BENCH_ANALYZER=tokens сохраняет исходный анализатор и используется по умолчанию
Каждый запуск сверяет результаты с исходной последовательной токенизацией
SPEEDUP считается относительно одного потока выбранного анализатора
C API автоматически выбирает AVX2 при поддержке процессором иначе используется скалярный matcher

AVX2 поиск по тем же шаблонам

```sh
make overview-bench BENCH_ANALYZER=simd BENCH_FILES="/path/to/logs/*.txt"
make overview-bench-debug BENCH_ANALYZER=simd BENCH_WORKERS=2 BENCH_FILES=res/cpp/simd.log
```

SIMD отбирает кандидатов блоками по 32 байта затем используется общая проверка шаблона
Первые байты берутся из запроса без специальных правил для ERROR и WARN
Для режима simd нужна поддержка AVX2 процессором иначе возвращается LQ_CALL_UNSUPPORTED
Режим candidates остаётся скалярной базой для сравнения

TUI с логами в отдельном терминале

Во втором терминале выполни `tty` и оставь его открытым

```sh
tty
```

В терминале проекта подставь полученный путь вместо `/dev/pts/7`

```sh
make overview-api-demo-debug GDB='gdb -tui -ex "set inferior-tty /dev/pts/7"'
```

## Как внести изменения

Задачи ведём в [Issues](https://github.com/pochtiTolstoy/logq/issues). Для работы над задачей создай ветку от актуального `main` в этом форке.

```sh
git switch main
git pull --ff-only origin main
git switch -c docs/update-readme
```

1. Перед открытием PR запусти `make` и `make test`.
2. Открой pull request в `main` репозитория `pochtiTolstoy/logq`. Кратко опиши изменения и как их проверял. Если PR закрывает задачу, добавь в описание `Closes #<номер>`.

Когда в форке включён GitHub Actions, CI собирает проект и запускает тесты для PR и при обновлении `main`.

В сообщениях коммитов указывай область и суть изменения, например `docs: update the quickstart`. Номер связанной задачи можно добавить в конце. Если хочешь проверять наличие номера автоматически, установи локальный хук командой `make hooks`.

## Лицензия

Код проекта распространяется по [лицензии MIT](LICENSE).

# Установка

## Установить

Проще всего поставить его как плагин kubectl через [krew](https://krew.sigs.k8s.io/):

```bash
kubectl krew install --manifest-url=https://github.com/tym83/mansplainetes/releases/latest/download/mansplain.yaml
kubectl mansplain get pods
```

К каждому релизу приложен собственный файл `mansplain.yaml` с контрольными суммами. Файл `plugins/mansplain.yaml` в репозитории — это шаблон, из которого он получается. Когда он работает плагином, в подсказках он называет себя `kubectl mansplain`, поэтому и жалоба на него подаётся командой `kubectl mansplain report`. Плагин запускает настоящий `kubectl` из вашего PATH и во всём остальном ведёт себя так же, как `mansplainctl`.

Можно установить и отдельную программу:

```bash
go install github.com/tym83/mansplainetes@latest
alias kubectl=mansplainetes   # if you really want the full experience
```

При такой установке программа называется `mansplainetes`. Чтобы получить её под именем `mansplainctl`, соберите её командой `go build -o mansplainctl .`.

## Он ничего не ломает

- kubectl запускается без изменений, с вашими аргументами, вводом и выводом. Код завершения передаётся как есть.
- Говорит он только в stderr и только тогда, когда stderr выведен на терминал; исключение — ответ на `report`. Поэтому каналы, скрипты и CI он не затрагивает. Когда ему нечего сказать, kubectl получает ваш stderr напрямую, так что и сам kubectl, и его плагины авторизации по-прежнему видят терминал.
- Сигналы SIGINT, SIGTERM и SIGHUP он передаёт kubectl. Если kubectl завершён сигналом, код завершения равен 128 плюс номер сигнала, как в командной оболочке.
- Сам себя он не запускает. Если под именем `kubectl` в вашем PATH находится `mansplainctl`, он сообщает об этом и завершает работу, а не вызывает себя бесконечно.
- Если плагин внутри него снова запускает kubectl и опять попадает на него, вложенный вызов обходится без комментариев.

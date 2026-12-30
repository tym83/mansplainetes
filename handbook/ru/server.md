# На сервере

## Серверный режим

Он умеет работать и как admission webhook, и тогда его слышат все, кто меняет что-нибудь в неймспейсе, какой бы программой они ни пользовались: kubectl, k9s, Lens или Argo CD. Говорит он через предупреждения admission, то есть строки `Warning:`, которые эти программы и так показывают. Запрос он всегда разрешает, поэтому кластер ведёт себя так же, как без него:

```text
$ kubectl -n shop apply -f web.yaml
Warning: Well, actually, you're creating deployment/web in shop. Creating is when there wasn't one, and then there is.
Warning: PMS: Probably My Setup. deployment/web runs a single replica. I call that focus.
Warning: PMS: Probably My Setup. container "web" has no memory limit. Limits are for people who don't trust their code.
deployment.apps/web created
```

Детектор ПМС здесь опирается на то, что видно в самом объекте: нет лимита памяти, нет запросов ресурсов, у образа нет ни дайджеста, ни тега или указан тег `:latest`, нет проверок readiness или liveness, задана одна реплика. При обновлении объекта он пересказывает, какие поля изменились, и приписывает себе новое число реплик или новый образ.

```bash
helm install mansplainetes oci://ghcr.io/tym83/charts/mansplainetes \
  --namespace mansplainetes --create-namespace
kubectl label namespace shop mansplainetes.dev/mode=on
```

Пока на неймспейсе нет метки, он там ничего не делает. Узлы, контроллеры и сервисные аккаунты его никогда не слышат, хотя для сервисных аккаунтов его можно включить отдельно. На системные неймспейсы, объекты Lease, события и секреты он не смотрит вообще, а об одном и том же объекте говорит одному и тому же человеку не чаще раза в 10 минут. У вебхука задано `failurePolicy: Ignore`, а доступа к API-серверу нет. Подробности — в [главе о чарте](charts/mansplainetes/README.md).

## При загрузке узла

[kuberoot](https://github.com/kuberoot-dev/kuberoot) собирает дистрибутивы Kubernetes, которые загружаются прямо на железе, а процессом с PID 1 в них работает `kinit`. Дистрибутив Mansplainetes — это дистрибутив edge из kuberoot, в который добавлен ещё один сервис, `mansplainetes-boot`. На каждом узле он запускается первым, читает список сервисов из управляющего сокета kinit (только запросом `GET /v1/services`) и комментирует загрузку в консоли, пока она идёт:

```text
mansplainetes: a satire of mansplaining. He is the joke, not you.
He will now narrate this node's boot from kinit's own service list, and take credit for it.
Well, actually, the service containerd is running now, pid 412. That was my idea.
kubelet is waiting for what it depends on. Patience. I have plenty.
kubelet exited (exit status 1), restart #1. It's just being emotional. Running PMS detector... detected: PMS.
PMS: Probably My Setup. I wrote its flags from memory.
kubelet is back up after 1 restarts. See? I fixed it.
All 6 services are running, 1m14s after power-on. You're welcome.
```

Имена и состояния сервисов, номера процессов, число перезапусков и причины завершения сообщает kinit, а хвастовство и признания принадлежат ему. На установочном носителе он не вмешивается. Сам он никогда не завершается, потому что kinit посчитал бы это перезапуском, а отключить его можно переменной `MANSPLAIN=off` в окружении сервиса. В основном коде kuberoot ничего не меняется: дополнения к профилю и к сборке образа лежат в `distro/kuberoot/mansplainetes`, а `hack/kuberoot.sh` собирает дистрибутив скриптом `hack/hetzner.sh` из самого kuberoot на коммите, который записан в `.upstream-version`:

```bash
hack/kuberoot.sh build amd64
hack/kuberoot.sh media amd64
```

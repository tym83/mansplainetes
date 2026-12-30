# Чарт вебхука

Этот чарт устанавливает серверный режим [Mansplainetes](https://github.com/tym83/mansplainetes) — валидирующий admission webhook, который пересказывает каждое изменение тому, кто его сделал, какой бы программой человек ни пользовался. Это сатира на менсплейнинг, и смеёмся мы над ним, а не над вами.

Говорит он через предупреждения admission, то есть строки `Warning:`, которые kubectl, k9s, Lens и Argo CD и так показывают. Запрос он всегда разрешает, поэтому кластер ведёт себя так же, как без него:

```text
$ kubectl apply -f web.yaml
Warning: Well, actually, you're changing spec.replicas, spec.template of deployment/web in shop. I'd have changed fewer things.
Warning: Scaling from 1 to 3 replicas was my idea, by the way.
Warning: PMS: Probably My Setup. container "web" runs nginx, with no tag, which means latest. Latest is the best version. Everyone knows that.
Warning: PMS: Probably My Setup. container "web" has no memory limit. Limits are for people who don't trust their code.
deployment.apps/web configured
```

Все факты в подсказках детектора ПМС взяты из самого объекта: нет лимита памяти, нет запросов ресурсов, у образа нет ни дайджеста, ни тега или указан `:latest`, нет проверок readiness или liveness (для Job это не считается), у Deployment или StatefulSet одна реплика. Мнения при этом его собственные.

## Установка

```bash
helm install mansplainetes oci://ghcr.io/tym83/charts/mansplainetes \
  --namespace mansplainetes --create-namespace
kubectl label namespace shop mansplainetes.dev/mode=on
```

Пока на неймспейсе нет метки, ничего не происходит.

## Чего он никогда не делает

- Не меняет, не отклоняет и не задерживает запросы. Вебхук всегда отвечает разрешением, у него заданы `failurePolicy: Ignore` и `sideEffects: None`, а ждут его не дольше 3 секунд.
- Не разговаривает с самим кластером: узлы, контроллеры и все остальные учётные записи `system:` он пропускает без комментариев. Сервисные аккаунты (Argo CD, Flux, операторы) тоже, если не задано `serviceAccounts=true`, а аккаунты из `kube-system` — в любом случае.
- Не смотрит на системные неймспейсы (`kube-*` и неймспейс, в котором установлен сам), узлы, объекты Lease, события и секреты.
- Не повторяется: об одной и той же операции с одним и тем же объектом он говорит одному человеку не чаще раза за `quietFor` (10 минут). Запрос с `--dry-run=server` он тоже комментирует, но в этот счёт не включает.
- Не помнит ничего за пределами этих 10 минут и не обращается к API-серверу. У вебхука нет ни прав RBAC, ни токена сервисного аккаунта.

## Параметры

| Параметр | По умолчанию | Что задаёт |
| --- | --- | --- |
| `namespaceLabel.key` / `.value` | `mansplainetes.dev/mode` / `on` | Метку, которая включает его в неймспейсе. |
| `excludedNamespaces` | `kube-system`, `kube-public`, `kube-node-lease` | Неймспейсы, в которых он не работает даже при наличии метки. Неймспейс самого чарта добавляется всегда. |
| `rules` | поды, сервисы, рабочие нагрузки и их `scale` | Какие изменения он комментирует. |
| `quietFor` | `10m` | Как часто он говорит с одним человеком об одном объекте. |
| `serviceAccounts` | `false` | Говорить ли с сервисными аккаунтами. |
| `off` | `false` | Отключает его, не удаляя. В файле с параметрами ключ нужно взять в кавычки: `"off": true`. |
| `certManager.enabled` | `false` | Брать ли сертификаты TLS у cert-manager. Иначе чарт один раз создаёт собственный удостоверяющий центр и хранит его. |
| `image.repository` / `.tag` | `ghcr.io/tym83/mansplainetes-webhook` / appVersion | Образ. |

Чтобы отключить его в одном неймспейсе, снимите метку: `kubectl label namespace <ns> mansplainetes.dev/mode-`.

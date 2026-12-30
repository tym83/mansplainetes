# Mansplainetes в Cozystack

[Cozystack](https://cozystack.io) — платформа для построения облаков, которая устанавливает приложения из каталогов. В этой папке лежит каталог Mansplainetes, в нём четыре приложения:

| Приложение | Что получает тенант |
| --- | --- |
| `Mansplainetes` | Admission-вебхук в одном из своих кластеров Kubernetes |
| `MansplainetesHandbook` | Этот справочник в виде сайта, который работает у тенанта |
| `MansplainetesLab` | Шесть упражнений с `mansplainctl`, которые выполняются в браузере |
| `MansplainetesWorkbench` | Все три приложения сразу, одним заказом |

## Подключить каталог

Каталог один раз подключает администратор кластера. Каталог — это OCI-артефакт, а его тег служит номером версии. Первый релиз с каталогом — v0.4.0.

```bash
cozypkg tap oci://ghcr.io/tym83/mansplainetes/catalog:v0.4.1
kubectl apply -f - <<EOF
apiVersion: cozystack.io/v1alpha1
kind: Package
metadata:
  name: mansplainetes.apps
spec:
  variant: default
EOF
```

Для команды `tap` нужна программа `flux`. Заказывать приложения из подключённого каталога может роль `super-admin` тенанта. Как установить обе программы и чего ждать от `cozypkg add`, рассказывает [инструкция по установке](../INSTALL.ru.md).

Команда `tap` подписи не проверяет. Каталог и образ с упражнениями подписывает workflow релиза, постоянный ключ для этого не нужен, а проверить подпись можно самостоятельно:

```bash
cosign verify ghcr.io/tym83/mansplainetes/catalog:v0.4.1 \
  --certificate-identity https://github.com/tym83/mansplainetes/.github/workflows/publish.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Чтобы обновить каталог, выполните `tap` ещё раз с новым тегом.

## Установить вебхук

Закажите `Mansplainetes` в панели Cozystack или примените манифест в неймспейсе тенанта. В поле `cluster` указывают имя кластера Kubernetes из того же тенанта:

```yaml
apiVersion: apps.cozystack.io/v1alpha1
kind: Mansplainetes
metadata:
  name: demo
  namespace: tenant-example
spec:
  cluster: apps
```

Теперь он работает в кластере, в неймспейсе `mansplainetes-demo`, но пока молчит. Чтобы он заговорил, поставьте метку на неймспейс, используя kubeconfig этого кластера:

```text
$ kubectl label namespace catalog-shop mansplainetes.dev/mode=on
namespace/catalog-shop labeled
$ kubectl -n catalog-shop create deployment web --image=nginx
Warning: Not to mansplain, but you're creating deployment/web in catalog-shop. Creating is when there wasn't one, and then there is.
Warning: PMS: Probably My Setup. deployment/web runs a single replica. I call that focus.
Warning: PMS: Probably My Setup. container "nginx" runs nginx, with no tag, which means latest. Latest is the best version. Everyone knows that.
Warning: PMS: Probably My Setup. container "nginx" has no memory limit. Limits are for people who don't trust their code.
Warning: PMS: Probably My Setup. container "nginx" has no resource requests. The scheduler should just know.
Warning: ...and 2 more things I'd have told you about, if you'd asked. You didn't.
deployment.apps/web created
```

| Параметр | По умолчанию | Что означает |
| --- | --- | --- |
| `cluster` | обязателен | Имя кластера Kubernetes, как его показывает панель. |
| `silent` | `false` | Заставить его замолчать, не удаляя. |
| `serviceAccounts` | `false` | Разговаривать и с сервисными аккаунтами, например с Argo CD и Flux. |
| `quietFor` | `10m` | Как долго он не говорит одному и тому же человеку об одном и том же объекте. |
| `timeoutSeconds` | `2` | Сколько секунд API-сервер ждёт его ответа, от 1 до 5. |

## Почему установка устроена так

Mansplainetes состоит из команды и admission-вебхука. Команду ставят на свой компьютер. Вебхук должен работать в том кластере, с пользователями которого он разговаривает, поэтому приложение устанавливает его в кластер тенанта и никогда не трогает управляющий кластер.

Точно так же Cozystack устанавливает в кластеры тенантов собственные дополнения. Приложение создаёт в тенанте один `HelmRelease`. Flux читает секрет `kubernetes-<cluster>-admin-kubeconfig` и устанавливает чарт вебхука в тот кластер, на который указывает этот секрет. Сам чарт лежит в [charts/mansplainetes](../charts/mansplainetes/README.md). При публикации он копируется в каталог, а отдельная проверка сверяет копию с оригиналом.

## Если вебхук сломался

Неисправный admission-вебхук может остановить все изменения в кластере. С этим такого не случится: у него `failurePolicy: Ignore`, и в приложении нет параметра, который это меняет. В песочнице мы ломали его разными способами и каждый раз создавали Deployment в неймспейсе с меткой:

| Что случилось с вебхуком | Что стало с Deployment |
| --- | --- |
| Пропал его под | Создан за 90 мс |
| Он принимал соединения и не отвечал | Создан за 2,1 с, после таймаута в 2 с |
| Кто-то удалил его неймспейс | Создан за 104 мс |

При удалении приложения вебхук удаляется из кластера, а пустой неймспейс остаётся. Если неймспейс до этого удалили вручную, вместе с ним пропали и данные Helm о релизе, поэтому конфигурация вебхука останется в кластере. Она ничему не мешает, и её можно удалить:

```bash
kubectl delete validatingwebhookconfiguration mansplainetes-demo
```

Порядок удаления не важен. Когда удаляют приложение Kubernetes, Cozystack сначала удаляет релизы, у которых имя этого кластера стоит в метке `cozystack.io/target-cluster-name`, и у нашего релиза она есть. Если секрета с kubeconfig уже нет, релиз удаляется без попытки связаться с кластером.

## Установить упражнения и справочник

Приложениям `MansplainetesLab` и `MansplainetesHandbook` не нужны никакие параметры. Если указать `host`, они откроются по вашему адресу, а сертификат выпустит cert-manager. Без этого параметра пробросьте порт сервиса. Вот пример для упражнений с именем `demo`:

```bash
kubectl -n tenant-example port-forward service/mansplainetes-lab-demo 8080:80
```

У приложения `MansplainetesWorkbench` три параметра: `cluster`, `labHost` и `handbookHost`. Без `cluster` оно установит только упражнения и справочник.

В упражнениях работает сам `mansplainctl`, собранный в WebAssembly. В браузере нет ни `kubectl`, ни кластера, поэтому страница их имитирует: объекты сохраняются, деплойменты раскатываются, образы с неверным тегом не скачиваются, а в неймспейсе с меткой срабатывает вебхук. Контейнеры при этом не запускаются. Те же [упражнения](https://tym83.github.io/mansplainetes/lab/) опубликованы на GitHub Pages.

## Разработка каталога

```bash
make -C marketplace gen     # после изменений в appdefs.yaml или values.schema.json
make -C marketplace check   # собрать каталог, проверить его, сломать и убедиться, что проверки это видят
tools/build-site.sh _site   # упражнения и справочник
```

Скрипт [tools/sandbox-e2e.sh](../tools/sandbox-e2e.sh) устанавливает приложения в тенант ещё до публикации. За пределами неймспейса тенанта он ничего не создаёт, поэтому `cozypkg tap` и панель Cozystack он не проверяет.

Релиз выпускают в два шага. Сначала тег `vX.Y.Z`, как и раньше, публикует образ вебхука и его чарт. Затем из ветки `main` вручную запускают workflow `publish` с этим тегом, и он публикует и подписывает каталог и образ с упражнениями. Запускать его нужно из `main`, потому что в подписи указана ветка, а запись в [index](index/mansplainetes.yaml) рассчитана на одну и ту же подпись для всех версий.

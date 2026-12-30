# Установка Mansplainetes

Mansplainetes — сатира на менсплейнинг в мире Kubernetes: коллега, который объясняет вам ваши же команды. Он существует в двух видах. `mansplainctl` — обёртка над `kubectl` для вашего компьютера. Admission webhook адресует свои замечания всем, кто меняет что-нибудь в пространстве имён, где его включили, но ни одному изменению не мешает. На этой странице описана установка обоих, а также документации и упражнений к ним.

## Что можно установить

| Приложение | Что оно делает | Cozystack | Любой Kubernetes | Свой компьютер |
| --- | --- | --- | --- | --- |
| Mansplainetes | Вебхук в одном кластере | да | да, с помощью Helm | нет: он отвечает API-серверу |
| Mansplainetes Handbook | Эта документация в виде сайта | да | да, с помощью Helm | [на сайте](https://tym83.github.io/mansplainetes/) |
| Mansplainetes Lab | Шесть упражнений с `mansplainctl` в браузере | да | да, с помощью Helm | [на сайте](https://tym83.github.io/mansplainetes/lab/) |
| Mansplainetes Workbench | Всё перечисленное выше одним заказом | да | нет: ему нужны Flux и каталог Cozystack; установите три чарта | нет |
| `mansplainctl` | Обёртка над `kubectl` | нет, это программа | нет, это программа | да, в Linux и macOS |

Чтобы понять, о чём речь, ничего не устанавливая, откройте [упражнения](https://tym83.github.io/mansplainetes/lab/).

## В Cozystack

[Cozystack](https://cozystack.io) — платформа для построения облаков. Её администратор подключает каталоги приложений, а тенанты заказывают из них.

### Что понадобится

- Cozystack 1.7.1 или новее: более ранние версии не умеют подключать каталог таким способом. Команды на этой странице выполнены на версии 1.8.1.
- Для подключения каталога — kubeconfig администратора платформы. Для заказа — kubeconfig тенанта или роль `super-admin` в нём. Роли `admin` доступны только приложения из состава Cozystack.
- Для вебхука — кластер Kubernetes, который тенант заказал в Cozystack (приложение `Kubernetes`). Документации и упражнениям кластер не нужен.
- Немного ресурсов: вебхук запрашивает 10m процессора и 32 МиБ памяти в кластере тенанта, документация и упражнения — по 10m и 16 МиБ в самом тенанте. Тома не нужны.

### Как получить cozypkg и flux

Понадобятся `cozypkg`, менеджер пакетов Cozystack, и программа `flux`, с помощью которой `cozypkg` скачивает каталог. Берите `cozypkg` из последнего релиза Cozystack, даже если сама платформа старше. Команды ниже кладут обе программы в `~/.local/bin`.

Linux (для процессора ARM укажите `ARCH=arm64`):

```bash
ARCH=amd64
mkdir -p ~/.local/bin && cd "$(mktemp -d)"
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-linux-$ARCH.tar.gz
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-checksums.txt
sha256sum --check --ignore-missing cozypkg-checksums.txt
tar -xzf cozypkg-linux-$ARCH.tar.gz -C ~/.local/bin cozypkg
curl -fsSLO https://github.com/fluxcd/flux2/releases/download/v2.10.2/flux_2.10.2_linux_$ARCH.tar.gz
curl -fsSLO https://github.com/fluxcd/flux2/releases/download/v2.10.2/flux_2.10.2_checksums.txt
sha256sum --check --ignore-missing flux_2.10.2_checksums.txt
tar -xzf flux_2.10.2_linux_$ARCH.tar.gz -C ~/.local/bin flux
cd - && export PATH="$HOME/.local/bin:$PATH"
```

macOS (для компьютера Mac с процессором Intel укажите `ARCH=amd64`):

```bash
ARCH=arm64
mkdir -p ~/.local/bin && cd "$(mktemp -d)"
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-darwin-$ARCH.tar.gz
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-checksums.txt
shasum -a 256 --check --ignore-missing cozypkg-checksums.txt
tar -xzf cozypkg-darwin-$ARCH.tar.gz -C ~/.local/bin cozypkg
curl -fsSLO https://github.com/fluxcd/flux2/releases/download/v2.10.2/flux_2.10.2_darwin_$ARCH.tar.gz
curl -fsSLO https://github.com/fluxcd/flux2/releases/download/v2.10.2/flux_2.10.2_checksums.txt
shasum -a 256 --check --ignore-missing flux_2.10.2_checksums.txt
tar -xzf flux_2.10.2_darwin_$ARCH.tar.gz -C ~/.local/bin flux
cd - && export PATH="$HOME/.local/bin:$PATH"
```

Каждая проверка должна вывести `OK`. После этого `cozypkg --version` выводит `cozypkg version v1.8.1`, а `flux --version` — `flux version 2.10.2`.

### Администратору: подключить каталог

Это делают один раз для всей платформы, с kubeconfig её администратора:

```bash
cozypkg tap oci://ghcr.io/tym83/mansplainetes/catalog:v0.4.2
```

```text
Tapped oci://ghcr.io/tym83/mansplainetes/catalog:v0.4.2
  OCIRepository/tap-mansplainetes-catalog
  PackageSource/mansplainetes.apps
Tapping installs nothing. Install an app with:
  cozypkg add mansplainetes.apps
A privileged install component is not installed until you confirm it with 'cozypkg add --allow-privileged'.
```

Теперь платформа знает о каталоге, но тенанты его ещё не видят. Приложения становятся доступны им, когда создан объект `Package`:

```bash
kubectl apply -f - <<EOF
apiVersion: cozystack.io/v1alpha1
kind: Package
metadata:
  name: mansplainetes.apps
spec:
  variant: default
EOF
kubectl wait package/mansplainetes.apps --for=condition=Ready --timeout=5m
```

После этого API-сервер Cozystack перезапускается, чтобы узнать о новых видах объектов. Это занимает до трёх минут. Дождитесь, пока новые виды появятся в списке и перезапуск закончится:

```bash
until kubectl api-resources --api-group=apps.cozystack.io 2>/dev/null | grep mansplainetes; do sleep 5; done
kubectl -n cozy-system rollout status deployment/cozystack-api
```

```text
mansplainetes               apps.cozystack.io/v1alpha1   true   Mansplainetes
mansplainetes-handbooks     apps.cozystack.io/v1alpha1   true   MansplainetesHandbook
mansplainetes-labs          apps.cozystack.io/v1alpha1   true   MansplainetesLab
mansplainetes-workbenches   apps.cozystack.io/v1alpha1   true   MansplainetesWorkbench
```

**Не нажимайте Enter в ответ на все вопросы `cozypkg add`.** В выводе команды `tap` предлагается выполнить `cozypkg add mansplainetes.apps`: эта команда создаёт такой же `Package`. Но в версии 1.8.1 она сначала спрашивает, какой вариант выбрать для каждого пакета платформы, который упомянут где-либо в зависимостях и не установлен, даже если каталогу он не нужен:

```text
PackageSource: cozystack.keycloak
Available variants:
  1. default
Select variant [1]:
```

Enter здесь означает согласие. На платформе без OIDC так установятся Keycloak, его оператор и пакет `cozystack.cozyplane-cilium-crds`, который относится к другому сетевому плагину. Если вы увидели такой вопрос, нажмите Ctrl-C: пока вы не ответили на последний вопрос, ничего не создаётся. Затем воспользуйтесь манифестом.

Команда `tap` не проверяет подписи. Каталог подписан тем процессом GitHub Actions, который его собрал, и до подключения подпись можно проверить программой [cosign](https://docs.sigstore.dev/cosign/system_config/installation/):

```bash
cosign verify ghcr.io/tym83/mansplainetes/catalog:v0.4.2 \
  --certificate-identity https://github.com/tym83/mansplainetes/.github/workflows/publish.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

### Тенанту: заказать приложения

Откройте в панели управления маркетплейс своего тенанта, выберите Mansplainetes и укажите в поле `cluster` имя одного из своих кластеров Kubernetes. Для документации и упражнений настройки не нужны.

То же самое манифестами, для тенанта `example`, кластер которого называется `apps`:

```bash
kubectl apply -f - <<EOF
apiVersion: apps.cozystack.io/v1alpha1
kind: Mansplainetes
metadata:
  name: demo
  namespace: tenant-example
spec:
  cluster: apps
---
apiVersion: apps.cozystack.io/v1alpha1
kind: MansplainetesHandbook
metadata:
  name: demo
  namespace: tenant-example
spec: {}
---
apiVersion: apps.cozystack.io/v1alpha1
kind: MansplainetesLab
metadata:
  name: demo
  namespace: tenant-example
spec: {}
EOF
```

Заказ готов, когда в столбце `READY` стоит `True`; обычно это занимает не больше минуты:

```bash
kubectl -n tenant-example get mansplainetes.apps.cozystack.io,mansplainetes-handbooks,mansplainetes-labs
```

### Пользоваться вебхуком

Теперь вебхук работает в кластере `apps`, в пространстве имён `mansplainetes-demo`. Получите kubeconfig этого кластера:

```bash
kubectl -n tenant-example get tenantsecret kubernetes-apps-admin-kubeconfig \
  -o go-template='{{index .data "admin.conf" | base64decode}}' > apps.kubeconfig
```

Затем перейдите к разделу [«Проверить вебхук»](#проверить-вебхук) и выполните его команды, предварительно задав `export KUBECONFIG=$PWD/apps.kubeconfig`.

### Открыть документацию и упражнения

Дайте сайту собственное имя, которое указывает на ingress вашего тенанта. Какие имена подходят, знает администратор:

```bash
kubectl -n tenant-example patch mansplainetes-lab demo --type merge -p '{"spec":{"host":"lab.example.org"}}'
```

Сертификат для сайта выпускает cert-manager, после чего сайт открывается по адресу <https://lab.example.org>. Для документации `host` задают так же.

Без имени сайт может открыть только администратор платформы, потому что ролям тенанта не разрешено перенаправлять порты:

```bash
kubectl -n tenant-example port-forward service/mansplainetes-lab-demo 8080:80
```

Тогда страница доступна по адресу <http://localhost:8080>. Service документации называется `mansplainetes-handbook-demo`.

### Обновить

Возьмите актуальную версию `cozypkg`, выполните `tap` с новым тегом и посмотрите, какую ревизию скачала платформа:

```bash
kubectl -n cozy-system get ocirepository tap-mansplainetes-catalog \
  -o jsonpath='{.spec.ref.tag}{"\n"}{.status.artifact.revision}{"\n"}'
```

```text
v0.4.2
sha256:8e21ef299f0cb4c220bb01ef8518105dab6027d3fa3fa2646ed66a0517005ff1
```

Сразу после `tap` во второй строке может оставаться прежний digest. Повторяйте команду, пока он не изменится; в нашей проверке на это ушло несколько секунд. Заказы тенантов после этого обновляются сами, добавлять каталог заново не нужно.

### Удалить

Сначала тенанты удаляют свои заказы:

```bash
kubectl -n tenant-example delete mansplainetes.apps.cozystack.io demo
kubectl -n tenant-example delete mansplainetes-handbook demo
kubectl -n tenant-example delete mansplainetes-lab demo
```

Затем администратор удаляет пакет и отключает каталог. Команда `cozypkg del` попросит подтверждения:

```bash
cozypkg del mansplainetes.apps
cozypkg untap mansplainetes.apps
```

В кластере тенанта остаётся пустое пространство имён `mansplainetes-demo`; удалите его командой `kubectl delete namespace mansplainetes-demo`. Если удалить пакет, пока заказы существуют, они продолжат работать, но увидеть или удалить их через `apps.cozystack.io` уже никто не сможет.

## В любом Kubernetes

Понадобятся `kubectl`, [Helm](https://helm.sh/docs/intro/install/) 3.8 или новее и права администратора кластера, потому что вебхук регистрируется для всего кластера. Cozystack, Flux и cert-manager не нужны. Команды ниже выполнены на Kubernetes 1.38 в [kind](https://kind.sigs.k8s.io/).

### Установить вебхук

```bash
helm install mansplainetes oci://ghcr.io/tym83/charts/mansplainetes --version 0.4.2 \
  --namespace mansplainetes --create-namespace --wait
```

### Проверить вебхук

Пока в пространстве имён нет метки `mansplainetes.dev/mode=on`, он ничего не говорит:

```bash
kubectl create namespace shop
kubectl label namespace shop mansplainetes.dev/mode=on
kubectl -n shop create deployment web --image=nginx
```

```text
Warning: Great question you didn't ask. You're creating deployment/web in shop. Creating is when there wasn't one, and then there is.
Warning: PMS: Probably My Setup. deployment/web runs a single replica. I call that focus.
Warning: PMS: Probably My Setup. container "nginx" runs nginx, with no tag, which means latest. Latest is the best version. Everyone knows that.
Warning: PMS: Probably My Setup. container "nginx" has no memory limit. Limits are for people who don't trust their code.
Warning: PMS: Probably My Setup. container "nginx" has no resource requests. The scheduler should just know.
Warning: ...and 2 more things I'd have told you about, if you'd asked. You didn't.
deployment.apps/web created
```

Начало фразы каждый раз другое. Deployment создаётся независимо от того, что он об этом скажет. Когда закончите, удалите пример командой `kubectl delete namespace shop`.

### Установить документацию и упражнения

```bash
helm install handbook oci://ghcr.io/tym83/charts/mansplainetes-handbook --version 0.4.2 \
  --namespace mansplainetes-docs --create-namespace --wait
helm install lab oci://ghcr.io/tym83/charts/mansplainetes-lab --version 0.4.2 \
  --namespace mansplainetes-docs --wait
kubectl -n mansplainetes-docs port-forward service/lab 8080:80
```

Откройте <http://localhost:8080>. Документация доступна через `service/handbook`. Чтобы опубликовать сайт, добавьте `--set host=lab.example.org`: чарт создаст Ingress и запросит сертификат у cert-manager. Если cert-manager в кластере нет, добавьте ещё `--set tls=false`, и сайт будет открываться по HTTP.

### Удалить

```bash
helm uninstall mansplainetes --namespace mansplainetes
helm uninstall handbook lab --namespace mansplainetes-docs
kubectl delete namespace mansplainetes mansplainetes-docs
```

Метки на ваших пространствах имён остаются и без вебхука ни на что не влияют.

## На своём компьютере

`mansplainctl` запускает тот `kubectl`, который у вас установлен, поэтому сначала установите [kubectl](https://kubernetes.io/docs/tasks/tools/).

### С помощью krew

Если вы пользуетесь [krew](https://krew.sigs.k8s.io/), менеджером плагинов для kubectl, он сам выберет нужный архив и проверит его контрольную сумму:

```bash
kubectl krew install --manifest-url=https://github.com/tym83/mansplainetes/releases/download/v0.4.2/mansplain.yaml
kubectl mansplain version --client
```

Удалить программу можно командой `kubectl krew uninstall mansplain`.

### Без krew

В каждом релизе есть архивы для Linux и macOS. Укажите в `OS` значение `linux` или `darwin`, а в `ARCH` — `amd64` или `arm64`:

```bash
OS=linux ARCH=amd64
cd "$(mktemp -d)"
curl -fsSLO https://github.com/tym83/mansplainetes/releases/download/v0.4.2/mansplain-v0.4.2-$OS-$ARCH.tar.gz
curl -fsSLO https://github.com/tym83/mansplainetes/releases/download/v0.4.2/mansplain.yaml
grep -A1 "mansplain-v0.4.2-$OS-$ARCH.tar.gz" mansplain.yaml
sha256sum mansplain-v0.4.2-$OS-$ARCH.tar.gz   # on macOS: shasum -a 256
```

Контрольные суммы записаны в манифесте для krew. Сравните два значения, которые вывели последние команды, и, если они совпадают, распакуйте программу:

```bash
mkdir -p ~/.local/bin
tar -xzf mansplain-v0.4.2-$OS-$ARCH.tar.gz
install kubectl-mansplain ~/.local/bin/mansplainctl
cd - && export PATH="$HOME/.local/bin:$PATH"
mansplainctl version --client
```

Чтобы удалить её, удалите файл `~/.local/bin/mansplainctl`.

## Если что-то не работает

**`cozypkg tap` завершается с ошибкой `exec: "flux": executable file not found in $PATH`.** `cozypkg` скачивает каталоги с помощью программы `flux`. Установите её, как описано в разделе [«Как получить cozypkg и flux»](#как-получить-cozypkg-и-flux).

**`cozypkg add` спрашивает о Keycloak или другом пакете, который вы не заказывали.** Нажмите Ctrl-C и создайте `Package` из манифеста, приведённого выше. Если вы уже ответили на вопросы, посмотрите, что создано, командой `kubectl get packages` и удалите то, чего на платформе раньше не было, например:

```bash
kubectl delete packages.cozystack.io cozystack.keycloak-operator cozystack.keycloak
```

Не используйте для этого `cozypkg del`. Вместе с Keycloak эта команда удаляет все пакеты, у которых он указан в зависимостях, а среди них `cozystack.cozystack-engine` — ядро платформы.

**Каталог подключён, но приложения не появляются.** Посмотрите на загрузку, каталог и пакет в таком порядке:

```bash
kubectl -n cozy-system get ocirepository tap-mansplainetes-catalog
kubectl get packagesource mansplainetes.apps
kubectl get package mansplainetes.apps
```

У первого, у которого в столбце `READY` стоит не `True`, причина написана в столбце `STATUS`. Если пакета нет, значит, выполнена только команда `tap`: создайте `Package`.

**`kubectl apply` отвечает `no matches for kind` или `the backend attempted to redirect this request`.** API-сервер Cozystack перезапускается; это происходит каждый раз, когда приложения добавляют или убирают. Повторите команду через несколько минут.

**Заказ отклонён с ошибкой `Forbidden`.** Вашей роли в тенанте недостаточно. Роли `admin` доступны только приложения из состава Cozystack; попросите роль `super-admin` или используйте kubeconfig тенанта.

**Заказ не переходит в состояние готовности.** Причина написана в его условиях:

```bash
kubectl -n tenant-example get mansplainetes.apps.cozystack.io demo -o jsonpath='{range .status.conditions[*]}{.type}={.status}: {.message}{"\n"}{end}'
```

**Заказ готов, но в кластере ничего не появляется.** Проверьте имя в поле `cluster`: заказ с неверным именем не завершается ошибкой. Причину администратор увидит в списке релизов:

```bash
kubectl -n tenant-example get helmreleases
```

```text
could not get KubeConfig secret 'tenant-example/kubernetes-apps-admin-kubeconfig'
```

**Он ничего не говорит.** Проверьте метку пространства имён и под вебхука:

```bash
kubectl get namespace shop --show-labels
kubectl get pods --all-namespaces -l app.kubernetes.io/name=mansplainetes
```

Он молчит и тогда, когда уже говорил с вами об этом же объекте в последние десять минут, когда изменение вносит сервисный аккаунт и когда на ответ ему нужно больше двух секунд: в этом случае API-сервер продолжает работу без него.

**Helm или под не может скачать образ с ghcr.io.** Всё, что здесь используется, открыто и не требует входа. Но если на вашем компьютере сохранился просроченный вход, реестр ответит отказом. Удалите его командами `helm registry logout ghcr.io` и `docker logout ghcr.io`.

**`kubectl port-forward` сообщает, что адрес уже используется.** Порт 8080 на вашем компьютере занят другой программой. Возьмите другой, например `18080:80`, и откройте <http://localhost:18080>.

**`mansplainctl` ведёт себя как обычный `kubectl`.** Так задумано для конвейеров и скриптов: сатира включается только в терминале. Это меняет переменная `MANSPLAIN=always`.

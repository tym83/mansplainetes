# Его собственные команды

## Его собственные команды

У него есть четыре собственные команды. То, что они печатают в stdout, верно и полезно само по себе. Комментирует он в stderr и только в терминале, поэтому в канал попадают одни факты.

### `review`: он смотрит на ваш YAML

```text
$ mansplainctl review -f shop/
Before you apply that, let a professional read it. That's me.
shop/scaling.yaml:5: high: horizontalpodautoscaler/web: scales on CPU utilization, but container "web" of deployment/web (shop/web.yaml:16) has no cpu request, and utilization is a percentage of the request [hpa-no-cpu-request]
    Fix: Set resources.requests.cpu on that container. Until then the autoscaler cannot compute the metric.
    A percentage of nothing. I put one in every slide.
shop/web.yaml:17: medium: deployment/web: container "web" runs nginx, with no tag, which means latest [floating-tag]
    Fix: Pin a version tag or a digest, so that every node runs the same image and a rollback has something to go back to.
    Latest is the best version. Everyone knows that.
shop/web.yaml:32: high: service/web: its selector (app=website) matches no pods defined in these files [service-no-target]
    Fix: Make the selector match the labels in the workload's spec.template.metadata.labels. If the pods are defined elsewhere, check it there.
    It's talking and nobody is listening. That has never happened to me.
...
3 objects in 2 files: 4 high, 4 medium, 3 low.
I'd have caught these before writing them. You're welcome.
```

Он читает файлы, каталоги (с флагом `-R` — вместе с вложенными) и стандартный ввод (`-f -`) и никогда не обращается к кластеру. У каждого замечания есть файл, строка, серьёзность, имя правила и способ исправления. Снисходительный тон принадлежит ему, но сами замечания — не вопрос вкуса:

| Серьёзность | Правила |
| --- | --- |
| high | `privileged`, `host-path` (с записью), `host-namespace` (PID, IPC), `dangerous-capability`, `plaintext-secret`, `wildcard-rbac`, `removed-api`, `duplicate-object`, `selector-mismatch`, `service-no-target`, `service-port-missing`, `hpa-no-target`, `hpa-no-cpu-request`, `pdb-blocks-drain` |
| medium | `floating-tag`, `no-memory-limit`, `no-requests`, `no-cpu-request`, `no-memory-request`, `runs-as-root`, `host-path` (только чтение), `host-namespace` (сеть), `hpa-fights-replicas`, `ingress-no-service`, `pdb-no-target`, `no-readiness-probe` (за сервисом) |
| low | `single-replica`, `no-disruption-budget`, `no-liveness-probe`, `no-readiness-probe`, `deprecated-api` |

Ссылки между объектами он проверяет в пределах того набора файлов, который вы ему дали. Так находятся сервис, чей селектор не выбирает ни одного пода, и автоскейлер или Ingress, которые указывают на несуществующий объект. Если какой-то из файлов прочитать не удалось, эти проверки он пропускает, потому что недостающий объект может быть в этом файле. Переменные окружения с учётными данными он называет по имени, но их значений никогда не печатает.

Если придраться не к чему, он всё равно находит, к чему, а потом признаёт, что это дело вкуса и менять ничего не нужно.

С флагом `-o json` команда печатает только замечания, без его реплик. Код завершения по умолчанию равен 0, поэтому в CI укажите `--fail-on`:

```bash
helm template . | mansplainctl review -f - --fail-on high   # exit code 2 on a high finding
```

Код завершения 1 означает, что какой-то файл прочитать не удалось.

### `brag`: его год

```text
$ mansplainctl brag
MY YEAR, by me.
- Looked at things 2 times. Mostly so nobody else had to.
- Personally delivered `set`, 2 times.
- Shipped 1 change. Single-handedly, if you don't count the hands.
- Described things 1 time. People tell me I'm very descriptive.
- Ran 1 rollout command, and I pretty much invented the word.
- Supported a stressed colleague who typed too emotionally 2 times.
Overall rating: exceeds expectations. Reviewed by: me.
Areas for improvement: other people.
Proposed next step: a title with "principal" in it.
What was counted, 2025-12-30 to 2026-12-29:
  VERB             WORKED   FAILED
  get                   2        1
  set                   2        0
  apply                 1        0
  delete                0        1
  describe              1        0
  rollout               1        0
  scale                 1        0
  total                 8        2
Days in use: 1. Counting since: 2026-12-29. Busiest: 2026-12-29, with 10 commands.
You typed all of them. "Failed" means that kubectl exited with an error code.
```

Команды, которые сработали, — это его достижения, а команды, которые завершились ошибкой, — это ваши эмоции. Под его отзывом о себе напечатаны числа за последние 365 дней, на которых этот отзыв основан; с флагом `-o json` печатаются только они. Команды учитываются, только пока он с вами разговаривает, поэтому в подсчёт не входят ни скрипты и каналы, ни команды, которые вы прервали по Ctrl-C.

### `mentor`: он рассказывает вам о вашем же объекте

```text
$ mansplainctl mentor deployment/web
This may be a bit advanced for you. Whoever set it up clearly had a plan. Take notes.
Not to mansplain, but a Deployment deploys. It's in the name. It keeps copies running, and copies means more than one. Usually.
What it is:    deployment/web in shop, created less than a minute ago
What it runs:  container web, image nginx:1.29-alpin, port 80
Looked after:  Kubernetes itself keeps its pods running; nothing owns the deployment
Traffic from:  service/web
Right now:     3 of 4 replicas ready, 2 on the latest revision
               pod web-556bf4b9ff-spbkz, container web: waiting, ImagePullBackOff
               pod web-556bf4b9ff-w8fsc, container web: waiting, ImagePullBackOff
Interesting, it says here that you changed it yourself. Anyway, as I was explaining:
Changed by:    kubectl-set on 2026-12-29 11:05 UTC (spec.template); kubectl-client-side-apply on 2026-12-29 11:05 UTC (metadata.annotations, metadata.labels, spec.progressDeadlineSeconds and 4 more); kubectl (spec.replicas). You ran `set` that day in a session with him, so the change by kubectl-set is probably yours
Any questions? I'll ask them for you.
```

Для этого он запускает только `kubectl get` с вашими параметрами подключения (`--context`, `--as` и другими). Из ответа он узнаёт, что запускает объект, кому он принадлежит, какие сервисы направляют на него трафик, в каком он состоянии и кто его менял. Значения секретов он никогда не показывает.

В `managedFields` записано, какой программой внесено изменение, но не записано, кем. Он считает изменение вашим, если оно сделано командой kubectl, которую вы в тот же день успешно выполнили при нём, и прямо пишет, на чём основан этот вывод. После этого он объясняет вам объект так, будто вы видите его впервые.

### `bingo`: карточка с его привычками

```text
$ mansplainctl bingo
Is this about me? For the record, it's pronounced BEEN-go.
+--------------+--------------+--------------+--------------+--------------+
| [X]          | [X]          | [X]          | [X]          | [ ]          |
| Corrected    | Gave you the | "Not to      | A tip on how | Told you to  |
| how you say  | wrong name   | mansplain,   | to delete    | calm down    |
| Kubernetes   |              | but"         |              |              |
+--------------+--------------+--------------+--------------+--------------+
| [ ]          | [X]          | [X]          | [X]          | [X]          |
| Pointed you  | Your idea    | Took credit  | "Told you."  | Reviewed     |
| at his       | became his   | for your     |              | your YAML    |
| laptop       | idea         | command      |              |              |
+--------------+--------------+--------------+--------------+--------------+
| [X]          | [X]          | [X]          | [X]          | [X]          |
| Put your     | "Well,       | Introduced   | "As a senior | Explained a  |
| work in his  | actually,"   | himself.     | engineer,"   | verb he      |
| review       |              | Nobody asked |              | didn't know  |
+--------------+--------------+--------------+--------------+--------------+
| [ ]          | [X]          | [ ]          | [X]          | [X]          |
| Texted       | "Just being  | Interrupted  | Found fault  | Explained    |
| twice, no    | friendly"    | you          | with nothing | your object  |
| reply        |              |              | wrong        | to you       |
+--------------+--------------+--------------+--------------+--------------+
| [X]          | [ ]          | [X]          | [X]          | [X]          |
| Blamed your  | Wrote the    | Invented     | Ran the PMS  | "You're      |
| mood         | RBAC from    | rollouts     | detector     | welcome."    |
|              | memory       |              |              |              |
+--------------+--------------+--------------+--------------+--------------+
20 of 25 squares closed.
BINGO: the third row, the fourth column, a diagonal.
That is enough for a complaint: mansplainctl report
```

Клетка закрывается, когда он сказал или сделал это при вас. Клетки раскладываются случайно, а новую карточку выдаёт флаг `--new`. Когда закрыт целый ряд, он сам подсказывает следующий шаг: `mansplainctl report`.

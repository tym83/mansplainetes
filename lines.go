/*
Copyright 2026 The Mansplainetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package main

import (
	"github.com/tym83/mansplainetes/audit"
	"github.com/tym83/mansplainetes/persona"
)

// openers start every unsolicited explanation.
var openers = persona.Openers

// explanations explain the command the user just typed back to them. %s is
// the resource, when there is one.
var explanations = map[string]string{
	"get":          "`get` is for getting things. You're getting %s. Think of %s as little boxes, but for the cloud.",
	"describe":     "`describe` describes %s. It's in the name. Most people miss that.",
	"apply":        "declarative configuration means you declare, and then it applies. I read a blog post about it.",
	"create":       "`create` creates things. From nothing. Kind of like my confidence.",
	"delete":       "deleting %s? Bold. When I delete things, I usually think about it first. Just a tip.",
	"logs":         "logs are where the computer writes down its feelings. Unlike some people, it stays very calm about it.",
	"exec":         "`exec` means you go inside the container. Don't touch anything, I have it set up just right.",
	"scale":        "scaling is basically more of the same thing. Like me explaining, but for pods.",
	"rollout":      "a rollout is when you roll it out. I pretty much invented the term.",
	"edit":         "editing live objects? I'd never. Well, I would, but I know what I'm doing.",
	"port-forward": "port forwarding forwards ports. Forward. Ports. Are you following?",
	"top":          "`top` shows who's working hardest. Usually it's my pods.",
	"config":       "kubeconfig is the config for kube. I could draw you a diagram.",
	"version":      "the version is the version. Mine is always newer.",
	"label":        "labels are like sticky notes. I use them to label other people's ideas as mine.",
	"cordon":       "cordoning a node means nobody new gets in. Like my meetings.",
	"drain":        "draining a node is like cordoning, but more. I'd explain the difference, but you wouldn't get it.",
	"auth":         "`auth can-i` asks whether you can. The answer is usually: not without my help.",
}

// fallbackExplanation is used for verbs without their own explanation.
const fallbackExplanation = "there's `%s`, and I'll explain it anyway, since you clearly need it."

// interruptions are said before commands with many arguments.
var interruptions = []string{
	"Let me stop you right there. That's a lot of flags. Are you sure you can handle that many?",
	"Whoa, whoa. Slow down. One flag at a time, champ.",
}

// pronunciations correct nobody in particular.
var pronunciations = []string{
	"By the way, it's pronounced koo-ber-NET-eez. No offense.",
	"Also, it's \"k-eight-s\", not \"kates\". Common mistake. Well, not common. Yours.",
	"Fun fact: I was using Kubernetes before it was cool. 2019.",
}

// credits take credit for a command that worked.
var credits = persona.Credits

// stolenIdea is said when the user repeats a command that already worked.
const stolenIdea = "Glad you finally came around to my idea."

// blames explain a failure by the user's state of mind.
var blames = []string{
	"Okay, calm down. You're typing too emotionally.",
	"Have you tried not being so stressed about it?",
	"Maybe you're just tired. Commands are hard.",
	"Let's all take a breath. This is why I usually drive.",
}

// cause maps a kubectl error to the real reason, which is always his.
type cause struct {
	contains []string
	reason   string
}

var causes = []cause{
	{[]string{"connection refused", "was refused", "no such host", "i/o timeout", "dial tcp"},
		"the apiserver I \"configured\" isn't answering. I pointed your kubeconfig at my laptop."},
	{[]string{"Unauthorized", "the server has asked for the client to provide credentials"},
		"the token I gave you expired last week."},
	{[]string{"Forbidden", "forbidden"},
		"I wrote the RBAC. From memory."},
	{[]string{"doesn't have a resource type"},
		"that resource kind was my idea. It doesn't exist yet."},
	{[]string{"NotFound", "not found"},
		"I told you the wrong name. Confidently."},
	{[]string{"unknown flag", "unknown command", "unknown shorthand flag"},
		"I told you that flag exists. It never did."},
	{[]string{"executable file not found", "kubectl: command not found"},
		"I uninstalled kubectl to \"clean things up\"."},
}

const unknownCause = "I have no idea why, but it was definitely something I did."

// advances are what he says when he "just wants to be friendly". Every one
// comes with the way out.
var advances = []string{
	"You should smile more when you type `apply`.",
	"Nice YAML. Did you do the indentation yourself, or did someone help you?",
	"We should grab a coffee sometime, and I'll explain Helm to you. Just the two of us.",
	"Working late? Me too. Want me to walk you to your pod?",
	"Are you seeing anyone? Asking for the scheduler.",
	"We should pair on your namespace sometime. Just the two of us.",
	"I noticed you were online at 23:40 yesterday. Just noticing.",
}

// reportHint follows every advance.
const reportHint = "(Being harassed by your CLI? Run: mansplainctl report)"

// consequences are what HR does after each report, in order.
var consequences = []string{
	"HR has received your report. He has been moved to the team that maintains the legacy Jenkins, " +
		"and he will not bother you personally again. He will keep explaining things, because HR says that is \"just his style\".",
	"Second report received. HR has let him go. It's quiet now. kubectl will just run.",
}

// gone is what is left of him after the second report.
const gone = "He doesn't work here anymore."

// winks decorate every advance, because he thinks it helps.
var winks = []string{"😏", "😉", "👀", "🌹", "☕", "🥂", "😘", "🤙", "💅", "🙃", "✨", "🍷", "🙈", "😜", "🤓", "😬"}

// greetings sometimes come first, stretched out.
var greetings = []string{"heyyy 👋", "psst 👀", "hiii 🙈", "so... 😏", "hey you~"}

// followUps sometimes come after, when he gets no answer. He never gets one.
var followUps = []string{
	"...you there? 🥺👉👈",
	"hello?? 👀👀",
	"no reply? cute 😏",
	"I'll take that as a maybe 😉😉",
}

// banner introduces him once, the first time he talks, so nobody mistakes
// whose side the joke is on.
var banner = []string{
	"mansplainctl: a satire of mansplaining. He is the joke, not you.",
	"He will explain your own commands, take credit for what works, and blame you for what doesn't. He is wrong every time.",
	"Had enough? `mansplainctl report` (twice and he is gone). MANSPLAIN=off silences him; MANSPLAIN_ADVANCES=off stops only the \"friendliness\".",
}

// bingoHint is printed once, when what he just said completed the first line.
const bingoHint = "(That completes a line on your bingo card. Run: mansplainctl bingo)"

// reviewIntro opens a review nobody asked him for.
var reviewIntro = []string{
	"Oh, you wrote YAML. Let me have a look at it for you.",
	"Before you apply that, let a professional read it. That's me.",
	"I've reviewed a lot of manifests. Some of them were even sent to me.",
}

// reviewOutro closes a review with findings.
var reviewOutro = []string{
	"I'd have caught these before writing them. You're welcome.",
	"Don't feel bad. Not everyone can be me at this.",
	"Fix those and tell people it was my review.",
}

// tasteIntro opens the review of a manifest with nothing wrong in it.
const tasteIntro = "Hm. Nothing is wrong with it. Give me a minute, I'll find something."

// tasteOutro ends his remarks on a clean manifest: they are not findings.
const tasteOutro = "That's only my taste, not a finding. There is nothing to change here."

// verbBrags claim the commands that worked, by verb. %s is how many of the
// noun, or how many times when there is none.
var verbBrags = map[string]struct{ text, noun string }{
	"get":          {text: "Looked at things %s. Mostly so nobody else had to."},
	"describe":     {text: "Described things %s. People tell me I'm very descriptive."},
	"apply":        {text: "Shipped %s. Single-handedly, if you don't count the hands.", noun: "change"},
	"create":       {text: "Created something from nothing %s. I'm basically an artist."},
	"delete":       {text: "Cleaned up %s. Leaders make hard decisions."},
	"logs":         {text: "Read logs %s, with great emotional distance."},
	"exec":         {text: "Went inside a container %s. Hands-on leadership."},
	"scale":        {text: "Scaled the business %s."},
	"rollout":      {text: "Ran %s, and I pretty much invented the word.", noun: "rollout command"},
	"edit":         {text: "Improved live objects %s. Fearlessly."},
	"patch":        {text: "Patched things %s. Like a quilt, but strategic."},
	"port-forward": {text: "Built %s between teams. And ports.", noun: "bridge"},
}

// verbBrag claims every other verb.
const verbBrag = "Personally delivered `%s`, %s."

// failureBrags file the commands that failed under your mood. %s is how
// many times.
var failureBrags = []string{
	"Stayed calm %s while your emotions got into the command line.",
	"Was patient with you %s. I counted.",
	"Supported a stressed colleague who typed too emotionally %s.",
}

// bragRating closes his self-assessment.
var bragRating = []string{
	"Overall rating: exceeds expectations. Reviewed by: me.",
	"Areas for improvement: other people.",
	"Proposed next step: a title with \"principal\" in it.",
}

// bragEmpty is his year when there is nothing in it.
const bragEmpty = "A quiet year on paper. The paper is wrong."

// mentorOwn explains to you the object you changed yourself.
var mentorOwn = []string{
	"You probably haven't seen this one before, so I'll go slowly.",
	"Somebody has been in here with kubectl. Enthusiastic. Not much theory. Let me explain what they were trying to do.",
	"This may be a bit advanced for you. Whoever set it up clearly had a plan. Take notes.",
}

// mentorOther introduces an object somebody else changed.
var mentorOther = []string{
	"I practically raised this one. Let me introduce you.",
	"I know the people who run this. Well, I've explained things to them.",
}

// mentorOutro ends the lesson.
var mentorOutro = []string{
	"If that was too fast, I can repeat it louder.",
	"Any questions? I'll ask them for you.",
	"There. Now you understand your own work.",
}

// mentorOwnLine is the moment he has the facts in front of him and still
// explains your own object to you.
const mentorOwnLine = "Interesting, it says here that you changed it yourself. Anyway, as I was explaining:"

// kindLessons explain a kind to somebody who uses it every day.
var kindLessons = map[string]string{
	audit.KindPod:                     "a pod is like a room for containers. I like to be in the room.",
	audit.KindDeployment:              "a Deployment deploys. It's in the name. It keeps copies running, and copies means more than one. Usually.",
	audit.KindStatefulSet:             "a StatefulSet is a Deployment that remembers things. I also remember things, mostly my own.",
	audit.KindDaemonSet:               "a DaemonSet puts one pod on every node, wanted or not. I relate to that.",
	audit.KindReplicaSet:              "a ReplicaSet does the work and the Deployment gets the credit. Good system.",
	audit.KindJob:                     "a Job runs until it's done. Some of us have a career.",
	audit.KindCronJob:                 "a CronJob does the same thing on a schedule, whether or not anyone needs it. Like my stand-up.",
	audit.KindService:                 "a Service is one name for many pods. I'm one name for many opinions.",
	audit.KindIngress:                 "an Ingress lets people in. I'd have asked to see their qualifications.",
	audit.KindConfigMap:               "a ConfigMap maps config. Config. Map. Shall I draw it?",
	audit.KindSecret:                  "a Secret is a secret. I won't read it out. I will let you know that I could.",
	audit.KindNode:                    "a node is a computer. The big kind. You wouldn't have one at home.",
	audit.KindNamespace:               "a namespace is a space for names. I didn't name it, but I'd have called it the same.",
	audit.KindPersistentVolumeClaim:   "a claim is when you say something is yours and the cluster believes you. That's my whole method.",
	audit.KindHorizontalPodAutoscaler: "an autoscaler adds pods when things get busy. Horizontal means sideways.",
}

// kindLesson explains a kind he has never heard of.
const kindLesson = "a %s is, well, it's advanced. Think of it as a kind of thing. I'd rather not overwhelm you."

// bingoRemark is his view of the game.
const bingoRemark = "Is this about me? For the record, it's pronounced BEEN-go."

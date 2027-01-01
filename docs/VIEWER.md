---
title: "MDDB Viewer - Imaging App for Clinicians"
slug: "docs/viewer"
description: "Install the MDDB Viewer and read CT and X-ray studies in it: find organs, measure, review marked places, follow them over time and keep a card for each patient."
status: publish
---

# MDDB Viewer - Imaging App for Clinicians

MDDB Viewer (v2.19.16) is a web app for people who read CT and X-ray studies
and do not run the server. They open its address in a browser, sign in with a
username and password, and see the studies of the collections their account may
read. The [`dicom` module](DICOM.md) of an MDDB server stores the studies and
everything made in the viewer. Users, settings and all other documents are in the
[admin panel](PANEL.md), a separate app with its own address.

![Reading station with an axial, a coronal and a sagittal image, a 3D view of the organs and the list of organs with their volumes](/images/viewer-station.webp)

*One study in the reading station. All images on this page show drawn scans of an
invented patient.*

> The viewer supports the decisions of a clinician and makes no diagnosis. It
> has not undergone conformity assessment as a medical device. Marked areas,
> measured changes and texts written by a language model are suggestions for a
> clinician to assess. An empty list never means that a person is healthy.

Operators start with the [installation](#quick-start). Clinicians who already have an
address and a password can go to [Find a patient](#find-a-patient). Both should read the
[limits](#limits).

## Quick start

You need an MDDB server with [authentication](AUTHENTICATION.md) on and the
[`dicom` module switched on](DICOM.md#quick-start).

1. Start the viewer from a checkout of the repository. Both compose files run it
   beside the server on port 3200:

   ```bash
   docker compose up -d --build mddb-viewer
   ```

2. [Create an account](#accounts) for the collection.
3. Open `http://localhost:3200` and sign in with it.
4. Choose the collection, enter a patient ID and press **Show studies**.
5. Press **Open** beside a study, or [add the first one](#add-a-study).

### Build the image alone

Use the root of the repository as the build context. The viewer shares code with
the panel, so `services/mddb-viewer` is not enough:

```bash
docker build -f services/mddb-viewer/Dockerfile -t mddb-viewer .
docker run -d --name mddb-viewer -p 3200:3200 \
  -e MDDB_SERVER=http://mddb.example.internal:11023 mddb-viewer
```

### Run it without Docker

This needs Node.js 24.3 or later:

```bash
cd services/mddb-viewer
npm ci
npm run build
MDDB_SERVER=http://localhost:11023 npm start
```

## Settings

| Variable | Default | Read | Meaning |
|---|---|---|---|
| `MDDB_SERVER` | `http://localhost:11023` | at start | Address of the MDDB server |
| `PORT` | `3200` | at start | Port the viewer listens on |
| `VIEWER_REFERENCE_COLLECTION` | not set | at start | Collection with studies of other patients that organs may be [compared with](#unusual-regions). Its name can be read without signing in |
| `VITE_GTM_ID` | not set | at build | ID of a Google Tag Manager container. Its scripts run on the page that shows patient images; without the variable no request is made |

## Put it on the network

The viewer serves plain HTTP. Put a reverse proxy with a TLS certificate in
front of it before anybody signs in from another machine, because passwords and
images pass through it.

Browsers talk only to the viewer, which passes requests under `/v1/` on to
`mddbd`. The server's own port can stay closed to them. All of the REST API is
reachable this way for a signed-in account, within its permissions.

Give clinicians the HTTPS address, for example `https://viewer.example.org`,
with their username and password. The panel has no link to it. The
address never contains a patient ID or a study, so a bookmark or the browser
history does not name a patient.

## Accounts

An administrator creates accounts in the panel under *Users*, or over REST. A
clinician needs `read` on the imaging collection:

```bash
curl -H "Authorization: Bearer $ADMIN_TOKEN" \
  http://localhost:11023/v1/auth/register \
  -d '{"username":"reader","password":"…"}'

curl -H "Authorization: Bearer $ADMIN_TOKEN" \
  http://localhost:11023/v1/auth/permissions \
  -d '{"username":"reader","collection":"imaging","read":true,"write":false,"admin":false}'
```

`read` covers everything in the collection, including patient names, IDs and
birth dates [if the server keeps them](DICOM.md#identifiers-and-ai-clients).
[AUTHENTICATION.md](AUTHENTICATION.md#granting-permissions) describes groups and
the other permissions.

| In the viewer | `read` | `read` and `write` |
|---|---|---|
| Images in three planes and 3D, distances, two dates side by side | yes | yes |
| Organs that were found, and the same place on all dates | yes | yes |
| Measure the spine, the aorta, the body and the other systems, compare the dates | yes | yes |
| Suspicious areas, stored notes and descriptions | yes | yes |
| Results of a study, patient card and compared explanations, to read, print or copy | yes | yes |
| Download the files of an entry | yes | yes |
| Approved explanations for the patient, to print or copy | yes | yes |
| Add a study | no | yes |
| Find, extract or delete an organ or a dense focus | no | yes |
| Run a segmentation model, choose which outline of an organ is in use | no | yes |
| Store the outlines of what was measured in the whole series | no | yes |
| Enter, change and delete facts, events, notes, results and files, store compared explanations | no | yes |
| Decide about a suspicious area or a place to review, write a conclusion | no | yes |
| Generate a description, draft and approve an explanation for the patient | no | yes |

Where a control is missing for lack of `write`, the page says so. A collection
the account may not read gives *Access refused*.

## Sign in and out

![Sign-in page with fields for username and password](/images/viewer-sign-in.webp)

**Sign out** in the header forgets the sign-in and removes the studies, images
and 3D models from the page. The same happens without a click in two cases:

- After 15 minutes without a click, key press or scroll. One minute before, a
  notice counts down and offers **Stay signed in**.
- When the sign-in expires (`MDDB_AUTH_JWT_EXPIRY` on the server) or the server
  refuses it.

The sign-in lasts as long as the browser tab and is kept in `sessionStorage`,
with the time of last use. The viewer writes no patient data or images to the
browser's storage, and the server tells the browser not to cache them.

Signing out does not revoke the token on the server. A copy of it stays valid
until it expires, so choose `MDDB_AUTH_JWT_EXPIRY` with that in mind.

## Find a patient

![List of the four studies of a patient, with the collection and the patient ID above and buttons to open a study, its results or the patient card](/images/viewer-studies.webp)

**Collection** lists the collections with studies that the account may read. If
there is one, it is chosen already. The **Patient ID** is the subject ID given at
the import. **Show studies** then lists the studies by date. From here you open a
study, its [results](#results-of-a-study), all dates [at once](#the-same-place-over-time)
or the [patient card](#patient-card).

### Add a study

1. Enter the patient ID, press **Show studies**, then **Add study**.
2. Drop a folder or a ZIP on the window, or choose files. The folder may be a
   whole study disc: only DICOM files, and ZIPs that hold some, are sent.
3. Press **Add study**. When the server has read the images, the window lists
   the series it stored and why it left out any others.
4. Press **Open the study**, or **Extract organs** to go straight on to them.

A study belongs to one patient ID. Adding it again under another one is refused.

## Read a study

The station shows a series in axial, coronal and sagittal images and in 3D, with
a crosshair that links them. The series of the study are on the left, with the
other dates of the patient below. On the right are the
[organs](#find-the-organs), the [spine, aorta and body](#spine-aorta-and-body), and
four tabs: **Review**, **Distances**, **Texts** and **Series**.

The buttons of a series on another date show it beside the open one, or lay it
over the open one as a mix, behind a curtain, or as a map of differences. Organ
outlines of both dates can be drawn over the images. The two series are laid
middle to middle, and three fields move the upper one in millimetres. For one
organ, [over time](#the-same-place-over-time) gives a closer fit.

A drag does what the chosen tool says, and the wheel moves through the images.

| Key | Action |
|---|---|
| Arrow keys | One image back or on |
| `Page Up`, `Page Down` | Ten images |
| `Home`, `End` | First and last image |
| `S`, `W`, `Z`, `P`, `C`, `M` | Tools: scroll, window, zoom, pan, crosshair, measure |
| `Shift` and an arrow key | What a drag with the tool does |
| `Enter` | Set an end of a distance at the crosshair |
| `1` to `4` | Window presets: soft tissue, lung, bone, brain |
| `+`, `-`, `0` | Zoom, and fit the image again |
| `R` | Reset zoom, position and window |
| `I` | Invert black and white |
| `F` | Fill the station with the active image, and back |
| `N`, `Shift` and `N` | Next and previous suspicious area |
| `Esc` | Cancel a distance or the choice of an organ |
| `?` | Show this list |

Distances are kept until the study is closed. They are not stored.

## Find the organs

**Find all** has the server look for every structure it knows in the CT series:
solid and hollow organs, lungs, muscles and bones. This can take a few minutes, and
**Stop the search** ends it; what was found until then stays. **All in 3D** then
fills the station with them.

![3D view of the liver, gallbladder, kidneys, pancreas, stomach, spleen and bladder in different colours between transparent ribs, spine and pelvis](/images/viewer-organs.webp)

The structures are listed in groups, each with a colour and a volume. The lungs,
muscles and bones start hidden, and the eye beside a name shows them. Go through the
images and check each outline before you rely on it. The arrow at the end of a line
opens the details.

- *at least* before a volume means that the scan ends inside the organ. The
  change of such a volume is not marked for review.
- *Check the outline* means that the organ is unusually large, so the outline
  may include structures beside it.

A structure without an outline has the result of the search:

- *not found*: nothing in its usual place looks like it. It can still be there. A
  gallbladder may be removed or collapsed.
- *cannot be assessed in this scan*: the scan does not allow an answer, for example
  because it ends inside the organ. The reason stands behind it.
- A sentence that the search failed or took too long says nothing about the scan.
  Search again.

**Search again** looks for one organ alone. If that fails, press **Point to it
yourself** and click inside it. *Other…* takes any structure you can name and click.
A bar above the images then shows the result: **Add a point** extends the outline, and
**Discard** deletes it.

### Outlines from a segmentation model

If the operator has [connected a segmentation model](DICOM.md#using-a-segmentation-model),
**Segmentation model** stands below the organs with the name of the model and what
it can outline. **Outline this series** or **Outline the whole study** starts it. The
job runs on the server, so you can go on working or close the page, and **Cancel the
job** stops it.

The pixel data of the series then leave the server and go to the service the operator
set up. The patient ID, name and dates are not sent. If the server holds a series
back, for example because its images may have text burned in, the page gives the
reason, and **Send it all the same** sends it after you have checked.

An organ can then have more than one outline. Its line says where the one in use comes
from, such as *by the server* or the name of the model. The details list all of them
under *Outlines of this organ*:

- **Show as a white line** draws another outline over the images, to compare the two.
- **Use this one** makes it the outline for measurements, reports and comparisons,
  for everyone who can read the collection.

An outline is out of date when the images of its series changed after it was made. It
stays in the list with that reason and cannot be drawn or used. Extract the organ
again. The outlines of a model are candidates to check, like those of the server.

## The same place over time

**Over time** shows one place of the body on every CT date at once. Press it
beside *Studies of …* in the list, or in the toolbar of the station; **One study**
goes back. Each date has its own image. The outlines of all dates lie in one 3D
view beside them, and one slider moves all images.

![The right kidney of four dates in one 3D view, and beside it one image per date at the level of a possible stone, each with the size and density of the stone](/images/viewer-over-time.webp)

*A possible stone in the right kidney on four dates.*

The view opens at the first possible stone. The kidneys and the gallbladder are
analysed for that, and until one is found the first organ that two dates have is
on the screen. Without organs it shows the whole scan. **Show** changes the place:

- An organ, extracted or not.
- A finding of the review. Each date then says whether a dense focus was seen
  there, with its size and density. A date that does not show it has a dashed
  ring where the server looked, and *Raised density* when the place is denser
  than the tissue around it.
- *A place I click*. Click it on any date. In the images of one study, **This
  place on all dates** or a right click does the same.
- *Whole scan*.

Each image gives the time before the newest study, the volume of the organ, how
closely its outline fits, and the mean and highest value within 5 mm of the
crosshair. **Overlay**, **Curtain** and **Difference** put two dates into one
image. With write access, *Conclusion* below the images stores a text about the organ
with the newest study.

### How the dates are laid onto each other

The server moves and turns the organ of each date until it fits the newest one.
A clicked place is carried over by the organ that holds it or lies nearest, and
the page names that organ. The further away the organ is, the less exact the
place, because organs move with the breath.

For a place in or near the spine, press **Use the spine**. The server then
measures the spine on the dates, and the vertebrae above and below carry the place
over. When the spine is measured already, this happens by itself for a place that
lies nearer to a vertebra than to an organ.

A date is marked *Approximate* when its organ is not extracted, when the outline
is far too large or does not fit, or when the scans hold different parts of the
organ. Another organ then gives the place, or the position in the scan if there
is none. Do not judge small differences on such a date. With write access,
**Extract on this date** or **Extract again** in the image has the server find the
organ, and the date is then laid onto the others again.

## Suspicious areas

The **Review** tab analyses the organs of one date with **Analyse this date**, or of
all with **Analyse all dates**, which also measures the
[spine, aorta and body](#spine-aorta-and-body). It lists what differs from the rest of an organ and
marks it on the images and in 3D:

1. Possible stones, each with an arrow. These are small dense foci in a
   kidney, the gallbladder or the urinary bladder whose place and density fit a stone.
2. Other dense foci, such as calcified vessels.
3. Other areas that are denser or less dense than the rest of the organ.
4. Unusual regions, whose density and texture look unlike what they were
   compared with ([below](#unusual-regions)).

![A possible stone of 7.7 millimetres marked with a circle and an arrow in three planes and in 3D, with its measurements and a table of all dates beside it](/images/viewer-review.webp)

Each entry gives its size and how it differs. For a dense focus there are also
its place and density in HU, the server's reasons, and a table of the focus on every
date with its change since it was last seen. **Diameters on the images** draws its
extents in the three planes. **The same place on every date** opens it
[over time](#the-same-place-over-time).

On a date that does not show the focus, the server measures the place where it
would lie. The entry gives the highest density there and how far it is above the
tissue around, and **Show the place of** a date opens that image. *Raised* can mean
an early or very small focus, and it can be noise. For comparison, the entry says
how many other places in the same organ would be marked the same way.

With write access, a clinician confirms or rejects a dense focus, marks another area
as relevant or not relevant, and can add a note. The decision is stored with the
series.

The stomach, the lungs and the bones are not searched, because they are uneven by
nature. Contrast agent can hide stones: the tab names the scans this applies to,
and no possible stone is suggested for them.

### Measurement errors

A value such as *160 ± 6 ml* has its measurement error behind it. For the
densest part of a small focus a range stands there instead, because it is more
likely too low than too high. **Measurement errors** in an entry lists what each
error comes from, such as the voxel size or the noise of the scan.

A change that is no larger than its error is marked *within the measurement
error*, and the volume of an organ is then not marked for review. The errors do
not cover an outline that is wrong as a whole, another breath or position, or
contrast agent. Outlines made by a server before 2.19.16 have no error. Extract
the organ again to get one.

A length or volume cannot be below 0. If its error reaches that far, the page gives
the upper end alone: *up to 3.4 mm*, or *2 mm (up to 5.4 mm)*. A
difference, an angle or a density can be below 0 and keeps its error on both sides:
*-2.8 ± 2.4 cm²*.

### Measurements of a possible stone

A dense focus of a kidney has **Measurements for planning** in its entry. The page
lists the diameters, the volume and the density, the third of the kidney, and the way
out of the calyx if it could be measured. *Planning factors* sets each value beside a
mark used in planning a treatment and says whether the difference lies within the
measurement error. The density of a small focus reads too low, and the page says so
when this applies.

![Tables with the size and density of a possible stone, the ways from the skin to it, its place in the kidney and the planning factors](/images/viewer-stone.webp)

**Ways to the skin on the axial image** draws three ways from the skin to the focus.
The tables say what each one passes through. A way through bone is dashed and
labelled.

![Axial image with three lines from a possible stone to the skin, to the side, to the back and between them, each with its length](/images/viewer-skin-distance.webp)

*Published estimates* says how often a treatment succeeded in the study groups of
[published models](DICOM.md#published-rates-of-success). Each has the score, the
measurements that went into it, a range if the source gives one, the study group
and the publication. If a model does not apply to the focus, the reason stands
there.

![Published estimates for a possible stone, one with a rate of the study group and others marked as not applicable, each with its publication](/images/viewer-estimates.webp)

The estimates are rates of groups of patients and no forecast for this one. The
viewer recommends no treatment. A focus that could not be measured has the reason in
its entry. Of more than 20 foci only the largest are measured this way.

### Extract a stone or another dense focus

**Extract** in the entry of a dense focus stores it as an outline of its own, on
every date it was seen. It is then listed below its organ with a colour, a volume
in mm³, three diameters and its density. **Alone in 3D** fills the view with it,
and **The focus over time** compares its outline between the dates. The name in
the entry can be changed at any time with **Rename**.

To extract a focus that is not in the list, open the details of the kidney or the
gallbladder in *Organs*, press **Extract a dense focus in it** and click the
middle of the focus.

### Unusual regions

The server divides an organ into small cubes, describes each by a vector and
compares it with four sets: the rest of the organ, up to three earlier dates, the
other kidney, and the same organ of other patients. A region unlike at least one
set is listed, with a score that says how far it stands out.
Vessels, the edge of the organ and an imprecise outline can stand out too.

![An unusual region of a kidney framed on the image, with its score against the rest of the organ, earlier dates and the other kidney](/images/viewer-unusual-region.webp)

- **Closest matches** are the places that come nearest to the region. **Side by
  side** opens one on an earlier date next to it, and **Go there** one in the
  same series.
- **Find similar places**, in the entry of any area, lists what looks most like
  it. Places in other patients are listed without a name and cannot be opened.
- **Score map** colours the images by the score, for one comparison or for all of
  them.

The comparison with other patients is off until somebody chooses the studies for
it, such as ones known to be normal. The operator names their collection in
`VIEWER_REFERENCE_COLLECTION`, and each account that shall use it needs `read` on
it. An account that can read several imaging collections can also choose one
under **Compare with reference collection**, or *none*. The choice applies from
the next analysis on.

If a [segmentation model](#outlines-from-a-segmentation-model) gives vectors, regions can
be compared by those in place of the ones the server makes. Only outlines that the model
made have them.

*Answers by organ* names each comparison that could not be made and why, for
example because there is no earlier date.

### Liver and pancreas density

For an analysed liver the tab shows its mean and median density in HU, away from
the surface and without vessels and foci. If the spleen is extracted in the same
series, the difference and the ratio between the two stand below. When the
density is uneven, a table gives the four parts of the liver. The density of the
pancreas stands beside that of the spleen in a part of its own.

**Low liver density** is a suggestion about the whole liver or one part of it,
with the server's reasons. A clinician confirms or rejects it like a dense focus.
Fat lowers the density, and so do other conditions; iron, some medicines and
contrast agent raise it. In a scan with contrast agent, or when it is not known
whether there was any, the values are shown with the reason and nothing is
suggested. Extract the kidneys and the spleen too: they show the server whether
contrast agent was used.

The density over time stands below the images of the liver in **Over time**, one
row per date with the change since the date before. A note names what limits the
comparison, such as another tube voltage.

### Changes between the dates

The tab compares the volume and density of each organ between the dates. The
bars in the chart are the measurement errors. Volume changes from 10 % on are
marked, and the limit can be changed.

## Spine, aorta and body

**Spine, aorta and body**, on the right below the organs, measures eight things in
a CT series. Press the button beside one. The server measures it, which can take
several minutes, and the values open below the images. **Measure all** does them all
for the open study and **On every date** for all dates of the patient.

**Levels to review** and **Places to review** list what reaches a
[limit of the server](DICOM.md#spine-aorta-and-body), with the value and what it
was compared with. Choose one to see it on the images or open it on every date. With
write access you confirm or reject it, and the decision is stored with the series.
A press on a row of a table or on a point of a chart moves all images there. The eye
beside the heading hides the lines and names on the images.

*What limits the result* stands beside the values and says what was not looked at, also
when a list is empty. The *algorithm confidence*, or *clarity* in some of them, says
how clearly the edges show in the scan. It is no probability of a disease.

### Spine

![Table of the vertebral bodies below the images, and one disc space listed for review because it is lower than those beside it](/images/viewer-spine.webp)

A table of the vertebral bodies has their heights, their density and the depth of the
canal. Others have the disc spaces and the curvature. The names of the levels stand on
the images. The page says when they are counted from the top of the scan because it
shows neither the ribs nor the sacrum.

### Aorta

![Chart of the largest diameter along the aorta with its limit, the cross-section at the crosshair, and a place that reaches 32 millimetres listed for review](/images/viewer-aorta.webp)

A chart has the largest diameter along the vessel. Beside it is the cross-section
nearest the crosshair. The table gives the largest diameter of each part and the
calcium.

### Body composition

![Axial image coloured by fat under the skin, fat in the belly and muscle, with the areas and a chart along the scan](/images/viewer-body.webp)

The fat under the skin and in the belly, the muscles and the circumference are
measured at the height of the third lumbar vertebra. There are also the volumes over the
abdomen and a chart along the scan. The weight and height stored with the scan stand
apart as *stated, not measured*.

### Abdominal wall

![Chart of the distance between the rectus muscles over the height, with the parts above the reference coloured and listed for review](/images/viewer-wall.webp)

The list has places where the layer of muscle and fascia has a gap with fat or bowel
behind it, with the size of the gap and what lies in it. A line on the images follows
the layer; it is dashed where the layer does not show.

The chart has the distance between the rectus muscles over the height, with a line at
the reference of the server. A part above it by more than the measurement error is
coloured in the chart and listed for review, so that somebody checks in the images
whether the muscles are that far apart or the outline of one is wrong. The table gives
the level of the widest place and how far it is from the umbilicus and the breastbone.

The groins are compared side with side, and the opening of the diaphragm for the
oesophagus is measured. If the scan does not show one of them, the page says why. Places
where the wall cannot be followed are folded away. They are for information and cannot
be confirmed or rejected.

### Bowel

![Contents of the bowel, a chart of its calibre along one part, and the borders between gas and fluid](/images/viewer-bowel.webp)

The first lines say how much of the bowel could be followed. Then come the gas, fluid
and dense contents by quadrant, the parts that were followed with their length and
calibre, and a chart of the calibre along a part. An arrow shows the direction in which
fluid collects.

### Blood vessels

![Notice that the scan has no contrast agent and that branches cannot be followed, above a chart of the diameter of the aorta](/images/viewer-vessels.webp)

*A scan without contrast agent.*

The branches need contrast agent in the blood. Without it the page says *No contrast
agent: branches cannot be followed* and shows the aorta, the iliac arteries where they
begin, the approximate course of the vena cava, and calcium.

With contrast agent there are the arteries, veins and portal veins the server could
follow, with a chart of the diameter along each and a table with the narrowest and widest
place. Vessels on both sides are compared with each other. **In 3D** draws the vessels
as tubes.

### Appendix

![Notice that a thin tube near the caecum may be the appendix, with a chart of its diameter and its position on the images](/images/viewer-appendix.webp)

The server follows a thin tube from the caecum. The first lines say whether one was
found, whether it may be something else, or why the scan allows no answer. Without
contrast agent the answer stays uncertain. For a tube there are its length, its outer
diameter with a chart, its contents, dense objects in it, the fat around it against fat
elsewhere, and fluid nearby. Nothing here says that the appendix is healthy or inflamed.

### Tendon attachments

![A dense focus beside the right greater trochanter with a ring on the images, its size and density, and a table of the attachments that were looked at](/images/viewer-tendons.webp)

The list has dense foci where tendons are attached to the pelvis and the upper thighs,
with their size, density and distance to the bone. A table says which attachments were
looked at. The muscle that bends the hip is compared side with side. CT does not show
tears or inflammation of tendons.

### Compare two dates

![Table of the changes of the aorta between two dates, with the change per year and the measurement error](/images/viewer-changes.webp)

**Changes over time** compares two dates of your choice: the spine level by level,
the aorta as a whole and in parts of 20 mm, and the body at the same height. For
the body a chart shows all measured dates. The spine has no
[measurement error](#measurement-errors), and its table gives the limit from which each
change is marked. Vessels are compared only when both scans are at the same phase of the
contrast agent.

What the bowel holds, how wide it is and where gas meets fluid differ from hour to
hour. The comparison lists these changes apart and marks none of them. The appendix moves
and fills too, and its changes are judged only if it was found on both dates.

### Keep the outlines

The values are stored with the series, so a study is measured once. With write access,
**Store outlines** keeps the outlines as well, for everyone who can read the collection.
**In 3D** then shows the spine, or the aorta with its calcium, and **Colours on the
image** colours the measured slice by tissue. The outlines of the wall and the bowel lie
over the images while their values are open. The vessels need no stored outlines to show
in 3D, and the appendix and the attachments of tendons have none.

The server refuses a series it cannot measure, such as one with thick slices, and
the page gives the reason. A series too large for the memory of the server is measured
in averaged voxels, in which small parts can be missing. The page, the results and their
text say so, and **For the operator of the server** names the setting to raise. The
vessels, the appendix and the attachments of tendons are never measured this way.

## Against published values

The volumes of organs, the density of the liver, the density of the first lumbar
vertebra, the heights of the disc spaces, the diameters of the aorta and the fat and
muscle at the third lumbar vertebra can be set beside
[published values](DICOM.md#published-reference-values). Open **Against published
values** below the measurement.

![Bars that place measured values in the ranges of published study groups, with the percentile and the name of each study](/images/viewer-reference-ranges.webp)

Each study has a bar of its own. The box is the range of the study group, the
diamond the value, and the line through it the measurement error. The text below
says whether the value lies within, above or below the range and at which
percentile, and names the group and the publication. If several studies
apply, they stand one below another, and a sentence says whether they agree. A
position in a group is no diagnosis.

A study that does not fit the patient or the scan is listed with the reason. If a
fact is missing, a link such as **Enter height** opens the
[patient card](#facts-about-the-patient). If the weight was taken too long before or
after the scan, a warning says by how many days. **Show reference ranges** hides or
shows all of this until the tab is closed.

## Patient card

**Patient card**, in the list of studies and in the station, puts everything known
about a patient on one page. The buttons at the top go to its parts.

![Patient card with sex, year of birth, operations and conditions, each marked as entered by a clinician](/images/viewer-patient-card.webp)

- **Patient** has the [facts about the patient](#facts-about-the-patient) and the
  values calculated from them for each study.
- **Timeline** has the studies, procedures, other events, results and notes in order
  of time, with the time that passed between two entries. It can show one kind
  alone. **Open** beside a study shows it.
- **Imaging over time** has tables with one column per date: the organs, the
  findings, and what was measured in the whole series, such as the spine and the
  aorta. A press on a finding goes to its place in the images.
- **Other results** has [results of other examinations](#results-of-other-examinations)
  by type.
- **Decisions and texts** has what clinicians decided about findings, their
  conclusions, the approved explanations and the stored calculations.

The card shows what is stored. *Not measured yet* says nothing about what a scan
shows. **Look for findings on all dates** analyses the newest outline of every
organ and follows its findings back through the earlier studies.

### Facts about the patient

The first part of the card holds what a scan does not measure: sex, year of birth,
height, weight, waist, and operations and conditions such as a single kidney, a removed
gallbladder, implants in the spine or known stone disease. Each one says whether a
clinician entered it or a study states it. What a clinician enters goes first. **Enter or
change facts** opens the form. Weight, height and waist have the day they were taken, and
the weight has a chart.

The facts give values that take the size of the patient into account, such as the
body mass index, the volume of an organ per body surface area and the muscle area
per height squared. A weight counts for a study up to 180 days away. An organ that
was entered as removed is listed as such in place of *not found*.

If a report lacks one of these facts, **Results** first shows which are missing and
what each would add. Enter them there, or press **Continue without**. An account
with `read` sees the list but cannot fill it in.

### Events and notes

![Timeline with a shock wave treatment, a note about it and the result of a stone analysis, with the time between them](/images/viewer-timeline.webp)

**Add an event** records something that happened besides the scans, such as a
treatment, a symptom, a laboratory value or a medication. Only the date and the
kind are required. If the day is not known, enter the month (`2025-03`) or the
year (`2025`); the time to the next entry is then marked *about*. After a stone
treatment, the form asks whether a later scan showed no stone.

**Add a note** at the top of the card records a remark. The same button beside a
study, an event or a result makes a note that belongs to it.

An entry can belong to a study, an event or result, an organ and a finding. A
finding can be chosen once it has a stored outline or a decision. Notes and results
that belong to a finding stand beside it under **Review** and on the page of
[results](#results-of-a-study), and those of a study or its organs in a part of
their own. New ones can be added in both places.

Notes and the conclusions of reports are stored as typed and may hold personal
data. Everybody who may read the collection can read them.

**Change** keeps the version before, which stays listed under *Earlier versions*.
**Delete** removes the entry with all its versions. If somebody else changed the
entry while you were editing it, the page says so and keeps what you typed.

### Results of other examinations

**Add a result** takes a blood or urine test, the composition of a stone, a
histology, an MRI or another examination: its date, its values, the conclusion of
the report, or both.

Paste the values with one per line and press **Read the lines**:

```
Potassium 4.2 mmol/L [3.5–5.1]
CRP 12 mg/L [<5] H
Colour: pale
```

Each line becomes a row with name, value, unit, stated range and mark. Check every
row against the original, correct it if needed, and save. A comma counts as the
decimal point. Lines without a value stay in the field, and the form does not save
until they are read or deleted.

![Blood results with one column per date, ranges stated by the laboratory and charts of each value](/images/viewer-other-results.webp)

The card has a table for each type of examination with a column per date. A value
with two or more dates has a chart, and the range the laboratory stated for each
date is shaded. Ranges and marks such as *low* are those of the laboratory. The
viewer converts and judges no value.

### Files

**Add a file**, at an event, a result or a note, keeps a PDF, PNG, JPEG or plain text
file with it, up to 20 for an entry and 20 MiB each unless the operator set another
limit. **Download** saves it on your computer; the viewer never opens a file in the
page. **Delete** removes it for everyone.

![Blood result of one date with an attached text file and buttons to download and delete it](/images/viewer-attachment.webp)

A file is stored as it is. It may hold personal data, and everybody who may read the
collection can download it. The printed card has the names of the files, and the text
for a language model leaves them out.

### Print the card or give it to a language model

**Print or save as PDF** prints the card black on white, with the patient ID on it
and the kinds of entries chosen in the timeline.

**Copy for a language model**, **Download as text** and **Download as JSON** leave
out the patient ID, the dates, notes, conclusions of reports and values in words.
Numbers stay, and the days are counted from the first entry. Names and units the
server does not know are left out too. **Include patient ID, dates, notes and texts
of reports** adds all of it; the text then tells who the patient is.

## Compare explanations

A dense focus seen again after shock wave treatment can be a fragment that was
left, a new stone, or a calcification the treatment did not touch. **Compare
explanations**, in the entry of a dense focus, has the server calculate how well
each fits the scans and the events. Enter the treatment in the
[patient card](#events-and-notes) first. If the comparison does not fit the focus,
the page gives the reasons.

![Comparison of three explanations with empty fields for the inputs of the clinician and a range from 0 to 100 percent for each explanation](/images/viewer-explanations.webp)

*Before any input is entered, every explanation can have any share.*

Every input has one of three marks:

- *Published* comes from studies, which are listed with their numbers of patients.
  You can put your own value in its place.
- *Measured* comes from the scans.
- *Assumed* is yours to enter, as a value in per cent, a range, or both. The
  fields start empty. The page says what to look for and suggests no number.

While inputs are missing, the result is a range for each explanation. With all of
them there is a share for each, with the lowest and highest it can reach within
the ranges. Two charts show which input moves the result most, and how the result
changes over one input. The page also lists which events were used and why others
were not.

This is a calculation from the inputs on the page. It is not a diagnosis and has
not been validated on patients. [DICOM.md](DICOM.md#comparing-explanations)
describes the method.

**Store the calculation** keeps it for the patient. It then stands on the
[patient card](#patient-card) and in the statistics of the
[results](#results-of-a-study), and a note says so when a later scan or a changed
event makes it out of date.

## Results of a study

**Results**, in the list of studies and in the station, puts a study on one page:

- the facts about the patient with their source, and the values calculated from them,
- the organs with volume, mean density, how each was outlined, and what
  [published values](#against-published-values) say,
- the density of the liver, alone and beside the spleen,
- the findings with an image, place, status and sizes; those a clinician rejected
  are folded away,
- the [spine, aorta and body](#spine-aorta-and-body), each part with a button to measure
  it if that was not done,
- organs, dense foci, the density of the liver and the spine, aorta and body
  [on every date](#spine-aorta-and-body-on-every-date),
- the statistics of the study, folded by organ and finding,
- the [notes and results](#events-and-notes) entered for the study, its organs and
  its findings,
- the conclusion about the study, which an account with write access can edit, and
  those about single organs.

![Page of results with the finding of a possible stone, its image, its place, its status and its sizes](/images/viewer-results.webp)

Organs that were not analysed yet are analysed when the page opens. A change is left
out when a volume is only a lower bound or the outline is unusually large. The extent of
a focus across the slices is known to about half their spacing either way, so the spacing
stands beside it. **Open in the station** goes to a finding.

**Print or save as PDF** prints the page black on white, with the patient ID on
it. Open the parts of the statistics that should be printed first. The published
estimates of a possible stone are left out of print and text until you tick
**Include published estimates in print and in the text of this page**.

### Spine, aorta and body on every date

For each of the eight measurements made on any date up to this study, the page has
a table with one row per date. The aorta, the body and the abdominal wall also have
a chart of the main values with their measurement errors. The levels of the spine
and the parts of the aorta that reached a limit are followed through all dates; the
others are folded away. Below stand the changes from the first to the newest date
with the rate per year, and trends once three dates have values.

A date that nobody measured stands in the table as *not measured*, with the reason
if the server gave one. **Measure this date** does it there, also for an account
with `read` only.

### Statistics

The [report of the server](DICOM.md#study-report) fills this part: every measure
with its error, the 95 % confidence intervals, the changes and trends between
the dates, what the organs were compared with, stored
[explanations](#compare-explanations) and the meaning of each measure. The limits of
the methods stand at the end, with the values that are absent because a fact about the
patient is missing. Preparing it can take a minute.

### Give the results to a language model

**Copy for a language model** and **Download as text** give the report as plain
text, and **Download as JSON** gives it to a program. The patient ID, the keys
and the dates are left out, and earlier studies appear as "about 12 months
before this scan". The facts about the patient stay, with an age band in
place of the year of birth, so read the text before you pass it on. Notes and
results of other examinations are in the report without what was typed in words.
**Include patient ID, keys and dates** adds what was left out; the text then tells
whose study it is. The conclusion about the study is never in it.

![Text of the report without a patient ID or dates, ready to be copied](/images/viewer-text.webp)

**Copy this page as text** and **Download this page as text** give what the page
shows. The patient ID, the dates, the year of birth, typed notes and names you gave to
outlines are left out until you tick **Include patient ID, dates and typed notes**.
Changes of the spine, the aorta and the body are only in the text of the report. Without
HTTPS the browser may refuse to copy, and the text is shown to be copied by hand.

### Explanation for the patient

**Explanation for the patient**, on the page of results, has the language model of
the server draft a text for the patient. An account with write access chooses the
language and the reading level and can add a note to the model.

The measurements and the status of the findings go to the model provider set up on
the server, without the patient's identity, dates or images. A note is sent as
typed, so do not put a name into it; the server refuses one that holds the ID, the
name or a date it knows. The draft shows exactly what was sent.
Before a draft is made, the page says how many findings nobody has decided about, and
**Decide them first** leads to them. The model is told to mention these only as
points the clinician will assess. Published estimates of treatments are not sent
unless **Include the published estimates of treatments** is ticked, because a patient
can read one as a promise.

A draft is not for the patient and cannot be printed. The clinician checks and
edits it and presses **Approve**. The approved text can then be printed on a page
of its own or copied, with a fixed note, the approving account and the time.
Open the draft again to approve a changed text in its place. Approved explanations
stay listed, and accounts with `read` can open them.

The page of results says when the server has not been set up for this. It uses
the same settings as the [machine-written
descriptions](DICOM.md#machine-written-descriptions).

## Limits

- Marked places are suggestions from fixed rules about density, size and shape. They
  name no disease, and the server can miss what a clinician would see.
- Organs are found in CT scans of the abdomen of adults. Other structures need your
  click or a [segmentation model](#outlines-from-a-segmentation-model).
- The branches of the blood vessels need contrast agent. The appendix stays uncertain
  without it. Contrast agent in turn hides stones and changes the density of the liver.
- The measurement errors do not cover an outline that is wrong as a whole.
- Published values and success rates are those of the cited study groups. They are no
  prediction for one patient.
- Distances, and the position of two series laid over each other by hand, are not stored.
- X-ray images can be viewed. Organs, reviews and measurements need a CT series with
  several images.
- A server older than the viewer may lack some of these functions. The viewer leaves
  their parts out.

[DICOM.md](DICOM.md#limits-of-this-release) has the limits of each method and of the
file formats.

## Messages

| Message | What to do |
|---|---|
| *This viewer needs a server with authentication on* | Set `MDDB_AUTH_ENABLED=true` on the server. The viewer shows no studies without it, also with `MDDB_DICOM_ALLOW_NO_AUTH=true` |
| *Medical imaging is switched off on this server* | Switch the `dicom` module on ([DICOM.md](DICOM.md#quick-start)) |
| *The server could not be asked who may sign in* | Check `MDDB_SERVER` and that the server runs, then press **Try again** |
| *Access refused* | Check the collection name, then grant `read` on it |
| *None of the chosen files is a DICOM file or a ZIP with DICOM files* | Choose the folder with the images. Unpack a ZIP that lies inside another ZIP first |
| *This study is already stored under another patient ID* | Add it with that ID, or have an administrator delete it there first |

## Development

```bash
cd services/mddb-viewer
npm ci
MDDB_SERVER=http://localhost:11023 npm run dev   # http://localhost:3200
npm test
npm run lint
```

`make dev-start` runs it in Docker with the other services, and
`make dev-logs-viewer` shows its log. The
[README of the service](https://github.com/tradik/mddb/blob/main/services/mddb-viewer/README.md)
describes the code, the colours and the type.

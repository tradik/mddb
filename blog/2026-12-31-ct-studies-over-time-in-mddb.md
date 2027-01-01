---
title: "Read CT Studies Over Time in MDDB 2.19.16"
slug: "blog/ct-studies-over-time-in-mddb"
status: publish
type: post
date: 2026-12-31
tags: [release, operations]
categories: [Releases]
excerpt: "MDDB 2.19.16 has a web app for clinicians. It finds organs in a CT, marks places to look at with their measurement error, and shows the same place on every date."
description: "The imaging module and viewer in MDDB 2.19.16: find organs in CT studies, follow them over the dates, and review marked places with their measurement error."
---

Whether a stone has grown, or the aorta has widened, shows only when the new CT lies
beside the old one. MDDB 2.19.16 has a module that stores CT and X-ray studies, and the
MDDB Viewer, a web app in which clinicians read them, measure and compare.

The software supports a decision and makes none. It marks places for a clinician to
look at, names no disease and recommends no treatment. It has not been assessed for
conformity as a medical device.

All images in this post show drawn scans of an invented patient.

## One study in the reading station

Clinicians open the address of the viewer, sign in and choose a patient. A study
opens in three planes and in 3D, and a crosshair links the images.

![Reading station with three planes, a 3D view and the list of organs with their volumes](/images/viewer-station.webp)

**Find all** has the server look for the organs of the abdomen, and for lungs, muscles
and bones. Each one gets a colour, a volume and an outline that you check in the
images. If the scan does not allow an answer for an organ, the list says why. An
operator who runs a segmentation model can connect it, and a clinician then chooses
which outline counts.

![Organs found in a CT, drawn in different colours between transparent bones](/images/viewer-organs.webp)

## The same place on every date

**Over time** puts all CT dates of a patient into one frame. The server turns and moves
the organ of each date until it fits the newest one, so one slider moves through the
same level of the organ on every date.

![A kidney on four dates, with a possible stone of 7, 10.1, 4.7 and 7.7 millimetres at the same place](/images/viewer-over-time.webp)

The possible stone above measures 7 mm in 2021, 10.1 mm in 2022, 4.7 mm in 2023 after a
treatment, and 7.7 mm in 2024. Each date shows the size and the highest density. On a
date without a visible focus, the server measures the place where it would lie.

## What gets marked, and how sure the number is

The **Review** tab lists possible stones, other dense foci, areas denser or less dense
than their organ, and regions whose texture differs from earlier dates or from the other
kidney. Each entry gives the reasons for the mark.

![A possible stone marked in three planes, with its size, density and history beside it](/images/viewer-review.webp)

Every size has its measurement error. The last scan has *7.7 ± 2.5 mm* and the one before
*4.7 ± 2.5 mm*. The largest diameter alone does not show growth here: the difference of
3 mm lies within the error of 3.6 mm, and the page says so. The volume rose by more than
its error, and the page shows that as well.

A clinician confirms or rejects a mark. The decision is stored with the study.

## The spine, the aorta and the rest of the series

Eight analyses measure a whole CT series: the spine, the aorta, fat and muscles,
the abdominal wall, the bowel, the blood vessels, the appendix and the attachments of
tendons around the pelvis. A place that reaches a limit is listed with its value and
the limit.

![Chart of the diameter along the aorta with a place of 32 millimetres listed for review](/images/viewer-aorta.webp)

The branches of the blood vessels need contrast agent. Without it, the viewer says so and
shows what remains: the aorta, the beginning of the iliac arteries, an approximate vena
cava and calcium.

Many measurements can be set beside published values for people of the same age and sex.
For a possible kidney stone there are published success rates of treatments. Both come with the
study group and the citation. They describe groups, and they do not predict what will
happen to one patient.

## A card for the patient

Scans are part of a history. The patient card has room for the rest: height and weight,
operations, treatments, laboratory results, notes and files. It lists them in order of
time between the studies.

![Timeline of a patient with a treatment, a note and the composition of a stone](/images/viewer-timeline.webp)

The page of results prints a study with its findings, or gives it as text without
the patient ID and the dates.

## What it does not do

- It gives no diagnosis. An empty list does not mean that a person is healthy.
- It finds organs in CT scans of the abdomen of adults. X-ray images can be viewed, and
  nothing is searched in them.
- It suggests no stones in a scan with contrast agent, because the agent can hide them.
- The measurement errors do not cover an outline that is wrong as a whole. Check the
  outline first.
- It sends no images to a model unless an operator connects one or gives an AI client
  access to the collection. Names, patient IDs and birth dates are dropped at the import
  by default.

## Try it

The module is off until an administrator switches it on, and it needs a server with
authentication. [Medical Imaging](/docs/dicom/) has the setup, the settings and the limits of
each method. The [guide to the viewer](/docs/viewer/) shows how to install the app and goes
through every screen.

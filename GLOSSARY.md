# Groundhog

Groundhog drives a Silhouette cutting machine from the command line. These are the words the project uses for the
machine, and for the ways of checking and caring for it.

## Language

**Cutter**:
The Silhouette machine groundhog talks to.
_Avoid_: Plotter, printer, device

**Holder**:
One of the cutter's two tool positions, numbered 1 and 2.
_Avoid_: Carriage, slot

**Tool**:
What sits in a holder and touches the material, such as a blade or a pen.
_Avoid_: Attachment

**Verified firmware**:
A firmware version that groundhog has been shown to work with, by completing the whole verification procedure on a
cutter that reports it.
_Avoid_: Supported, compatible, validated

### Jobs

**Job**:
Everything sent to the cutter for one piece of artwork, as an ordered list of passes. Drawing with a pen is a job too.
_Avoid_: Plot, print

**Pass**:
One part of a job, done with a single tool and a single set of settings.
_Avoid_: Layer, step

**Artwork**:
The shapes a job draws or cuts, designed elsewhere, with their own positions and real size.
_Avoid_: Design, drawing, image

**Shape**:
One outline in the artwork, open or closed, that a tool follows.
_Avoid_: Path, object, element

**Layer**:
A named group of shapes in the artwork file, used to choose what goes in a pass. A layer belongs to the file, a pass to
the job.
_Avoid_: Group

**Hatching**:
Lines that groundhog adds inside a filled area of the artwork, so that the area comes out solid. A fill is part of the
artwork; hatching is what groundhog does about it.
_Avoid_: Fill, shading

**Placement**:
Where a job's artwork goes on the mat: its offset, rotation, scale, and copies. It applies to every pass alike.
_Avoid_: Layout, position, transform

**Mat**:
The sticky carrier sheet that holds the material and feeds through the cutter, named by its size.
_Avoid_: Board, sheet, bed

**Material preset**:
Named settings, such as force, speed, and depth, for using a tool on a material.
_Avoid_: Profile, cut settings

**Starter preset**:
A material preset that comes with groundhog, confirmed by a test cut or test drawing.
_Avoid_: Default preset, built-in preset

**Cancel**:
Ending a running job early. The cutter finishes the movement it has planned before it lifts the tool, so this is not an
emergency stop.
_Avoid_: Stop, abort, kill

### Checking and care

**Test cut**:
A small shape cut to check settings for a material. It changes nothing stored on the cutter.
_Avoid_: Test, calibration cut

**Test drawing**:
A small shape drawn to check a pen and its settings. Like a test cut, it changes nothing stored on the cutter.
_Avoid_: Test, pen test

**Calibration**:
Measuring an error in the cutter's output and correcting for it.
_Avoid_: Adjustment, tuning

**Maintenance**:
Physical care of the cutter, such as cleaning it, replacing a blade, or positioning the carriage for access.
_Avoid_: Service

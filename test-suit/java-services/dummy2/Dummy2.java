public class Dummy2 {
    public static void main(String[] args) {
        int counter = 0;
        while (true) {
            counter++;
            System.out.printf("[dummy2] INFO  heartbeat count=%d ts=%s%n", counter, java.time.Instant.now());
            System.err.printf("[dummy2] ERROR simulated error count=%d ts=%s%n", counter, java.time.Instant.now());
            try { Thread.sleep(7000); } catch (InterruptedException e) { break; }
        }
    }
}
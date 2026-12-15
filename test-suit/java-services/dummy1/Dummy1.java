public class Dummy1 {
    public static void main(String[] args) {
        int counter = 0;
        while (true) {
            counter++;
            System.out.printf("[dummy1] INFO  counter=%d timestamp=%s%n", counter, java.time.Instant.now());
            System.err.printf("[dummy1] WARN  counter=%d timestamp=%s%n", counter, java.time.Instant.now());
            try { Thread.sleep(5000); } catch (InterruptedException e) { break; }
        }
    }
}